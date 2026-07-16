package e2e

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/summer/quick_match/internal/matchcore"
	"github.com/summer/quick_match/internal/matchoutbox"
	"github.com/summer/quick_match/internal/matchpersist"
	"github.com/summer/quick_match/internal/matchservice"
	"github.com/summer/quick_match/internal/messaging"
	"github.com/summer/quick_match/internal/notifyservice"
	"github.com/summer/quick_match/internal/order"
	"github.com/summer/quick_match/internal/orderpersist"
	"github.com/summer/quick_match/internal/orderstore"
	"github.com/summer/quick_match/internal/settlepersist"
	"github.com/summer/quick_match/internal/settleservice"
	symbolrules "github.com/summer/quick_match/internal/symbol"
	"github.com/summer/quick_match/internal/symbolstore"
	"github.com/summer/quick_match/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type memoryBroker struct {
	messages []messaging.Message
}

type sliceConsumer struct {
	topic   string
	message messaging.Message
}

type fixedDealID struct {
	id int64
}

func (b *memoryBroker) Publish(_ context.Context, topic string, key string, value any) error {
	b.messages = append(b.messages, messaging.Message{Topic: topic, Key: key, Value: value})
	return nil
}

func (c sliceConsumer) Consume(ctx context.Context, topic string, handler messaging.Handler) error {
	if topic != c.topic {
		return nil
	}
	return handler(ctx, c.message)
}

func (g *fixedDealID) NextID() (int64, error) {
	g.id++
	return g.id, nil
}

func TestOrderMatchSettleFlow(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	seedSymbol(t, db)
	seedBalance(t, db, 10, "USDT", "1000", "200")
	seedBalance(t, db, 10, "BTC", "0", "0")
	seedBalance(t, db, 20, "USDT", "0", "0")

	broker := &memoryBroker{}
	submitter := order.NewSubmitter(order.NewValidator(symbolstore.NewProvider(db)), broker)
	orderStore := orderpersist.NewStore(db)

	engine, err := matchcore.NewEngine(matchcore.SymbolSpec{Symbol: "BTC-USDT", TickSize: 1, LotSize: 1})
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}
	processor, err := matchservice.NewProcessor("BTC-USDT", engine, &fixedDealID{id: 9000})
	if err != nil {
		t.Fatalf("NewProcessor() error = %v", err)
	}
	outbox := matchoutbox.NewStore(db)
	dealStore := matchpersist.NewStore(db)
	settleProcessor, err := settleservice.NewProcessorFromProvider(ctx, "BTC-USDT", symbolstore.NewProvider(db))
	if err != nil {
		t.Fatalf("NewProcessorFromProvider() error = %v", err)
	}
	settleStore := settlepersist.NewStore(db, orderstore.NewOwnerProvider(db))

	submitAndProcessOrder := func(req order.SubmitRequest) {
		t.Helper()
		if _, err := submitter.SubmitLimitOrder(ctx, req); err != nil {
			t.Fatalf("SubmitLimitOrder() error = %v", err)
		}
		message := broker.messages[len(broker.messages)-1]
		if err := orderpersist.NewWorker(sliceConsumer{topic: messaging.TopicOrders, message: message}, orderStore).Run(ctx); err != nil {
			t.Fatalf("order persist Run() error = %v", err)
		}
		if err := matchservice.NewWorker(sliceConsumer{topic: messaging.TopicOrders, message: message}, processor, outbox, broker).Run(ctx); err != nil {
			t.Fatalf("match Run() error = %v", err)
		}
	}

	submitAndProcessOrder(order.SubmitRequest{UserID: 20, OrderID: 1001, Symbol: "BTC-USDT", Side: order.SideSell, Price: "100", Quantity: "2"})
	submitAndProcessOrder(order.SubmitRequest{UserID: 10, OrderID: 1002, Symbol: "BTC-USDT", Side: order.SideBuy, Price: "100", Quantity: "2"})

	matchMessage := broker.messages[len(broker.messages)-1]
	if matchMessage.Topic != messaging.TopicMatchResults {
		t.Fatalf("last topic = %s, want match results", matchMessage.Topic)
	}
	if err := matchpersist.NewWorker(sliceConsumer{topic: messaging.TopicMatchResults, message: matchMessage}, dealStore).Run(ctx); err != nil {
		t.Fatalf("match persist Run() error = %v", err)
	}
	if err := settleservice.NewWorker(sliceConsumer{topic: messaging.TopicMatchResults, message: matchMessage}, settleProcessor, settleStore).Run(ctx); err != nil {
		t.Fatalf("settle Run() error = %v", err)
	}
	if err := notifyservice.NewWorker(sliceConsumer{topic: messaging.TopicMatchResults, message: matchMessage}, broker, orderstore.NewOwnerProvider(db)).Run(ctx); err != nil {
		t.Fatalf("notify Run() error = %v", err)
	}

	var deal model.Deal
	if err := db.First(&deal, "id = ?", 9001).Error; err != nil {
		t.Fatalf("deal First() error = %v", err)
	}
	if deal.TakerOrderID != 1002 || deal.MakerOrderID != 1001 || deal.QuoteAmount != "200" {
		t.Fatalf("deal = %+v", deal)
	}
	assertBalance(t, db, 10, "USDT", "1000", "0")
	assertBalance(t, db, 10, "BTC", "2", "0")
	assertBalance(t, db, 20, "USDT", "200", "0")
	notifications := 0
	for _, message := range broker.messages {
		if message.Topic == messaging.TopicUserNotifications {
			notifications++
		}
	}
	if notifications != 2 {
		t.Fatalf("user notifications = %d, want 2", notifications)
	}
}

func TestCancelAndAmendFlow(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	seedSymbol(t, db)

	broker := &memoryBroker{}
	submitter := order.NewSubmitter(order.NewValidator(symbolstore.NewProvider(db)), broker)
	engine, err := matchcore.NewEngine(matchcore.SymbolSpec{Symbol: "BTC-USDT", TickSize: 1, LotSize: 1})
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}
	processor, err := matchservice.NewProcessor("BTC-USDT", engine, &fixedDealID{id: 9000})
	if err != nil {
		t.Fatalf("NewProcessor() error = %v", err)
	}
	outbox := matchoutbox.NewStore(db)

	processLastOrderMessage := func() {
		t.Helper()
		message := broker.messages[len(broker.messages)-1]
		if err := matchservice.NewWorker(sliceConsumer{topic: messaging.TopicOrders, message: message}, processor, outbox, broker).Run(ctx); err != nil {
			t.Fatalf("match Run() error = %v", err)
		}
	}
	notifyLastOrderEvent := func() {
		t.Helper()
		message := broker.messages[len(broker.messages)-1]
		if message.Topic != messaging.TopicOrderEvents {
			t.Fatalf("last topic = %s, want order events", message.Topic)
		}
		if err := notifyservice.NewWorker(sliceConsumer{topic: messaging.TopicOrderEvents, message: message}, broker, nil).RunOrderStateEvents(ctx); err != nil {
			t.Fatalf("notify order state Run() error = %v", err)
		}
	}

	if _, err := submitter.SubmitLimitOrder(ctx, order.SubmitRequest{UserID: 20, OrderID: 1001, Symbol: "BTC-USDT", Side: order.SideSell, Price: "100", Quantity: "2"}); err != nil {
		t.Fatalf("SubmitLimitOrder() error = %v", err)
	}
	processLastOrderMessage()
	if _, err := submitter.CancelOrder(ctx, order.CancelRequest{UserID: 20, OrderID: 1001, Symbol: "BTC-USDT"}); err != nil {
		t.Fatalf("CancelOrder() error = %v", err)
	}
	processLastOrderMessage()
	notifyLastOrderEvent()

	var cancelEvent model.OrderStateEvent
	if err := db.First(&cancelEvent, "event_id = ?", "order_state:cancel:1001").Error; err != nil {
		t.Fatalf("cancel event First() error = %v", err)
	}
	if cancelEvent.Status != string(matchcore.OrderStatusCanceled) || cancelEvent.Reason != "cancel_requested" {
		t.Fatalf("cancel event = %+v", cancelEvent)
	}

	if _, err := submitter.SubmitLimitOrder(ctx, order.SubmitRequest{UserID: 20, OrderID: 1002, Symbol: "BTC-USDT", Side: order.SideSell, Price: "100", Quantity: "2"}); err != nil {
		t.Fatalf("SubmitLimitOrder() error = %v", err)
	}
	processLastOrderMessage()
	if _, err := submitter.AmendLimitOrder(ctx, order.AmendRequest{UserID: 20, OrderID: 1002, Symbol: "BTC-USDT", Price: "101", Quantity: "2"}); err != nil {
		t.Fatalf("AmendLimitOrder() error = %v", err)
	}
	processLastOrderMessage()
	notifyLastOrderEvent()

	var amendEvent model.OrderStateEvent
	if err := db.First(&amendEvent, "event_id = ?", "order_state:amend:1002").Error; err != nil {
		t.Fatalf("amend event First() error = %v", err)
	}
	if amendEvent.Status != string(matchcore.OrderStatusNew) || amendEvent.Reason != "amend_requested" {
		t.Fatalf("amend event = %+v", amendEvent)
	}

	var outboxCount int64
	if err := db.Model(&model.OrderEventOutbox{}).Where("event_id IN ?", []string{"order_state:cancel:1001", "order_state:amend:1002"}).Count(&outboxCount).Error; err != nil {
		t.Fatalf("outbox Count() error = %v", err)
	}
	if outboxCount != 2 {
		t.Fatalf("order event outboxes = %d, want 2", outboxCount)
	}
	orderStateNotifications := 0
	for _, message := range broker.messages {
		if message.Topic == messaging.TopicUserNotifications {
			if _, ok := message.Value.(messaging.UserOrderStateNotification); ok {
				orderStateNotifications++
			}
		}
	}
	if orderStateNotifications != 2 {
		t.Fatalf("order state notifications = %d, want 2", orderStateNotifications)
	}
}

func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	name := strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	db, err := gorm.Open(sqlite.Open("file:"+name+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("gorm.Open() error = %v", err)
	}
	if err := model.AutoMigrate(db); err != nil {
		t.Fatalf("AutoMigrate() error = %v", err)
	}
	return db
}

func seedSymbol(t *testing.T, db *gorm.DB) {
	t.Helper()

	saved, err := model.NewSymbolFromRule(symbolrules.Symbol{
		Code:       "BTC-USDT",
		BaseAsset:  "BTC",
		QuoteAsset: "USDT",
		PriceScale: 0,
		QtyScale:   0,
		TickSize:   1,
		LotSize:    1,
		Status:     symbolrules.StatusTrading,
	})
	if err != nil {
		t.Fatalf("NewSymbolFromRule() error = %v", err)
	}
	saved.CreatedAt = time.Unix(1, 0)
	saved.UpdatedAt = time.Unix(1, 0)
	if err := db.Create(&saved).Error; err != nil {
		t.Fatalf("symbol Create() error = %v", err)
	}
}

func seedBalance(t *testing.T, db *gorm.DB, userID int64, asset string, available string, frozen string) {
	t.Helper()

	if err := db.Create(&model.Balance{
		UserID:    userID,
		Asset:     asset,
		Available: available,
		Frozen:    frozen,
		CreatedAt: time.Unix(1, 0),
		UpdatedAt: time.Unix(1, 0),
	}).Error; err != nil {
		t.Fatalf("balance Create() error = %v", err)
	}
}

func assertBalance(t *testing.T, db *gorm.DB, userID int64, asset string, available string, frozen string) {
	t.Helper()

	var balance model.Balance
	if err := db.First(&balance, "user_id = ? AND asset = ?", userID, asset).Error; err != nil {
		t.Fatalf("balance First() error = %v", err)
	}
	if balance.Available != available || balance.Frozen != frozen {
		t.Fatalf("balance %d/%s = %s/%s, want %s/%s", userID, asset, balance.Available, balance.Frozen, available, frozen)
	}
}
