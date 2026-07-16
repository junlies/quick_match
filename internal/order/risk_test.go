package order

import (
	"context"
	"errors"
	"testing"
)

type fakeRiskProvider struct {
	profile  RiskProfile
	err      error
	requests []RiskRequest
}

func (p *fakeRiskProvider) RiskProfile(_ context.Context, req RiskRequest) (RiskProfile, error) {
	if p.err != nil {
		return RiskProfile{}, p.err
	}
	p.requests = append(p.requests, req)
	return p.profile, nil
}

func TestProviderRiskCheckerAllowsNormalOrder(t *testing.T) {
	provider := &fakeRiskProvider{profile: RiskProfile{
		AccountStatus:       AccountStatusNormal,
		SymbolAllowed:       true,
		MaxOrdersInWindow:   10,
		MaxOrderNotional:    "1000000000000",
		DailyNotional:       "100",
		MaxDailyNotional:    "1000000000000",
		MaxCancelsInWindow:  20,
		MaxAmendsInWindow:   20,
		ReferencePrice:      6312345,
		MaxPriceDeviationBP: 100,
	}}

	decision, err := NewProviderRiskChecker(provider).CheckOrder(context.Background(), riskOrder())
	if err != nil {
		t.Fatalf("CheckOrder() error = %v", err)
	}
	if !decision.Allow || decision.Reason != "" {
		t.Fatalf("decision = %+v, want allow", decision)
	}
	if len(provider.requests) != 1 || provider.requests[0].Order.ID != 1001 {
		t.Fatalf("provider requests = %+v", provider.requests)
	}
}

func TestProviderRiskCheckerRejectReasons(t *testing.T) {
	tests := []struct {
		name    string
		profile RiskProfile
		reason  string
	}{
		{name: "account frozen", profile: RiskProfile{AccountStatus: AccountStatusFrozen, SymbolAllowed: true}, reason: RiskReasonAccountFrozen},
		{name: "account cancel only", profile: RiskProfile{AccountStatus: AccountStatusCancelOnly, SymbolAllowed: true}, reason: RiskReasonAccountCancelOnly},
		{name: "account disabled", profile: RiskProfile{AccountStatus: AccountStatusDisabled, SymbolAllowed: true}, reason: RiskReasonAccountDisabled},
		{name: "symbol not allowed", profile: RiskProfile{AccountStatus: AccountStatusNormal, SymbolAllowed: false}, reason: RiskReasonSymbolNotAllowed},
		{name: "user rate", profile: RiskProfile{AccountStatus: AccountStatusNormal, SymbolAllowed: true, OrdersInWindow: 10, MaxOrdersInWindow: 10}, reason: RiskReasonUserRateLimit},
		{name: "order notional", profile: RiskProfile{AccountStatus: AccountStatusNormal, SymbolAllowed: true, MaxOrderNotional: "100"}, reason: RiskReasonOrderNotionalLimit},
		{name: "daily notional", profile: RiskProfile{AccountStatus: AccountStatusNormal, SymbolAllowed: true, DailyNotional: "200", MaxDailyNotional: "300"}, reason: RiskReasonDailyNotionalLimit},
		{name: "excessive cancels", profile: RiskProfile{AccountStatus: AccountStatusNormal, SymbolAllowed: true, CancelsInWindow: 5, MaxCancelsInWindow: 5}, reason: RiskReasonExcessiveCancels},
		{name: "excessive amends", profile: RiskProfile{AccountStatus: AccountStatusNormal, SymbolAllowed: true, AmendsInWindow: 5, MaxAmendsInWindow: 5}, reason: RiskReasonExcessiveAmends},
		{name: "price deviation", profile: RiskProfile{AccountStatus: AccountStatusNormal, SymbolAllowed: true, ReferencePrice: 10000, MaxPriceDeviationBP: 100}, reason: RiskReasonPriceDeviationLimit},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			order := riskOrder()
			if tt.reason == RiskReasonPriceDeviationLimit {
				order.Price = 10200
			}
			decision, err := NewProviderRiskChecker(&fakeRiskProvider{profile: tt.profile}).CheckOrder(context.Background(), order)
			if err != nil {
				t.Fatalf("CheckOrder() error = %v", err)
			}
			if decision.Allow || decision.Reason != tt.reason {
				t.Fatalf("decision = %+v, want reject %s", decision, tt.reason)
			}
		})
	}
}

func TestProviderRiskCheckerWrapsProviderError(t *testing.T) {
	providerErr := errors.New("risk db unavailable")
	_, err := NewProviderRiskChecker(&fakeRiskProvider{err: providerErr}).CheckOrder(context.Background(), riskOrder())
	if !errors.Is(err, ErrRiskUnavailable) || !errors.Is(err, providerErr) {
		t.Fatalf("CheckOrder() error = %v, want ErrRiskUnavailable and provider error", err)
	}
}

func riskOrder() NormalizedOrder {
	return NormalizedOrder{
		ID:             1001,
		UserID:         42,
		Symbol:         "BTC-USDT",
		Side:           SideBuy,
		Price:          6312345,
		Quantity:       123450,
		NotionalAmount: "779258990250",
	}
}
