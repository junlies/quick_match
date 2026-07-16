package matchcore

import "testing"

func TestExportSnapshotAndRestore(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 1001, UserID: 10, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 3})
	mustProcess(t, engine, Order{ID: 1002, UserID: 11, Symbol: "BTC-USDT", Side: SideSell, Price: 101, Quantity: 2})
	mustProcess(t, engine, Order{ID: 1003, UserID: 12, Symbol: "BTC-USDT", Side: SideBuy, Price: 90, Quantity: 4})

	state := engine.ExportSnapshot()
	if state.Symbol != "BTC-USDT" || state.Sequence != engine.Sequence() || len(state.Bids) != 1 || len(state.Asks) != 2 {
		t.Fatalf("snapshot = %+v", state)
	}
	if state.Asks[0].Price != 100 || state.Asks[0].Orders[0].ID != 1001 || state.Bids[0].Orders[0].ID != 1003 {
		t.Fatalf("snapshot ordering = %+v", state)
	}

	restored, err := NewEngineFromSnapshot(testSpec(), state)
	if err != nil {
		t.Fatalf("NewEngineFromSnapshot() error = %v", err)
	}
	result := mustProcess(t, restored, Order{ID: 2000, UserID: 20, Symbol: "BTC-USDT", Side: SideBuy, Price: 101, Quantity: 5})
	if len(result.Deals) != 2 ||
		result.Deals[0].MakerOrderID != 1001 ||
		result.Deals[1].MakerOrderID != 1002 ||
		result.Sequence <= state.Sequence {
		t.Fatalf("restored result = %+v, snapshot sequence %d", result, state.Sequence)
	}
}

func TestNewEngineFromSnapshotRejectsSymbolMismatch(t *testing.T) {
	_, err := NewEngineFromSnapshot(testSpec(), SnapshotState{Symbol: "ETH-USDT"})
	if err == nil {
		t.Fatal("NewEngineFromSnapshot() error = nil, want symbol mismatch")
	}
}
