package matchcore

import (
	"math/rand"
	"os"
	"strconv"
	"testing"
)

func TestRandomLimitOrderConsistency(t *testing.T) {
	seed := int64(20260716)
	if value := os.Getenv("QUICK_MATCH_RANDOM_SEED"); value != "" {
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			t.Fatalf("invalid QUICK_MATCH_RANDOM_SEED %q", value)
		}
		seed = parsed
	}
	random := rand.New(rand.NewSource(seed))
	engine := mustEngine(t)
	oracle := newNaiveBook()

	for i := int64(1); i <= 200; i++ {
		order := Order{
			ID:       i,
			Symbol:   "BTC-USDT",
			Side:     randomSide(random),
			Price:    int64(90 + random.Intn(21)),
			Quantity: int64(1 + random.Intn(5)),
		}
		got := mustProcess(t, engine, order)
		want := oracle.process(order)
		if got.Status != want.Status || got.RemainingQty != want.RemainingQty || len(got.Deals) != len(want.Deals) {
			t.Fatalf("seed=%d step=%d got=%+v want=%+v", seed, i, got, want)
		}
		for j := range got.Deals {
			if got.Deals[j].MakerOrderID != want.Deals[j].MakerOrderID || got.Deals[j].Price != want.Deals[j].Price || got.Deals[j].Quantity != want.Deals[j].Quantity {
				t.Fatalf("seed=%d step=%d deal[%d] got=%+v want=%+v", seed, i, j, got.Deals[j], want.Deals[j])
			}
		}
	}
}

func randomSide(random *rand.Rand) Side {
	if random.Intn(2) == 0 {
		return SideBuy
	}
	return SideSell
}

type naiveBook struct {
	bids []Order
	asks []Order
}

func newNaiveBook() *naiveBook {
	return &naiveBook{}
}

func (b *naiveBook) process(order Order) ProcessResult {
	incoming := order
	incoming.RemainingQty = order.Quantity
	var deals []Deal
	for incoming.RemainingQty > 0 {
		idx := b.bestOpposite(incoming)
		if idx < 0 {
			break
		}
		var maker *Order
		if incoming.Side == SideBuy {
			maker = &b.asks[idx]
		} else {
			maker = &b.bids[idx]
		}
		qty := minInt64(incoming.RemainingQty, maker.RemainingQty)
		incoming.RemainingQty -= qty
		maker.RemainingQty -= qty
		deals = append(deals, Deal{TakerOrderID: incoming.ID, MakerOrderID: maker.ID, Symbol: incoming.Symbol, Price: maker.Price, Quantity: qty})
		if maker.RemainingQty == 0 {
			if incoming.Side == SideBuy {
				b.asks = append(b.asks[:idx], b.asks[idx+1:]...)
			} else {
				b.bids = append(b.bids[:idx], b.bids[idx+1:]...)
			}
		}
	}
	status := statusFor(OrderTypeLimit, TimeInForceGTC, order.Quantity, incoming.RemainingQty)
	if incoming.RemainingQty > 0 {
		if incoming.Side == SideBuy {
			b.bids = append(b.bids, incoming)
		} else {
			b.asks = append(b.asks, incoming)
		}
	}
	return ProcessResult{OrderID: order.ID, Status: status, RemainingQty: incoming.RemainingQty, Deals: deals}
}

func (b *naiveBook) bestOpposite(order Order) int {
	best := -1
	for i := range b.asks {
		if order.Side != SideBuy || order.Price < b.asks[i].Price {
			continue
		}
		if best < 0 || b.asks[i].Price < b.asks[best].Price || (b.asks[i].Price == b.asks[best].Price && b.asks[i].ID < b.asks[best].ID) {
			best = i
		}
	}
	for i := range b.bids {
		if order.Side != SideSell || order.Price > b.bids[i].Price {
			continue
		}
		if best < 0 || b.bids[i].Price > b.bids[best].Price || (b.bids[i].Price == b.bids[best].Price && b.bids[i].ID < b.bids[best].ID) {
			best = i
		}
	}
	return best
}
