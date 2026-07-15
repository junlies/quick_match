package matchcore

import "testing"

func benchmarkSpec() SymbolSpec {
	return SymbolSpec{
		Symbol:     "BTC-USDT",
		BaseAsset:  "BTC",
		QuoteAsset: "USDT",
		PriceScale: 100,
		QtyScale:   100000000,
		TickSize:   1,
		LotSize:    1,
	}
}

func BenchmarkProcessNonCrossingInserts(b *testing.B) {
	engine, err := NewEngine(benchmarkSpec())
	if err != nil {
		b.Fatalf("NewEngine() error = %v", err)
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_, err := engine.Process(Order{
			ID:       int64(i + 1),
			Symbol:   "BTC-USDT",
			Side:     SideBuy,
			Price:    int64(100 + i%100),
			Quantity: 1,
		})
		if err != nil {
			b.Fatalf("Process() error = %v", err)
		}
	}
}

func BenchmarkProcessCrossingOrders(b *testing.B) {
	engine, err := NewEngine(benchmarkSpec())
	if err != nil {
		b.Fatalf("NewEngine() error = %v", err)
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_, err := engine.Process(Order{
			ID:       int64(i*2 + 1),
			Symbol:   "BTC-USDT",
			Side:     SideSell,
			Price:    100,
			Quantity: 1,
		})
		if err != nil {
			b.Fatalf("maker Process() error = %v", err)
		}

		_, err = engine.Process(Order{
			ID:       int64(i*2 + 2),
			Symbol:   "BTC-USDT",
			Side:     SideBuy,
			Price:    100,
			Quantity: 1,
		})
		if err != nil {
			b.Fatalf("Process() error = %v", err)
		}
	}
}

func BenchmarkProcessMixedInsertAndMatch(b *testing.B) {
	engine, err := NewEngine(benchmarkSpec())
	if err != nil {
		b.Fatalf("NewEngine() error = %v", err)
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		var order Order
		if i%2 == 0 {
			order = Order{
				ID:       int64(i + 1),
				Symbol:   "BTC-USDT",
				Side:     SideSell,
				Price:    100,
				Quantity: 1,
			}
		} else {
			order = Order{
				ID:       int64(i + 1),
				Symbol:   "BTC-USDT",
				Side:     SideBuy,
				Price:    100,
				Quantity: 1,
			}
		}

		if _, err := engine.Process(order); err != nil {
			b.Fatalf("Process() error = %v", err)
		}
	}
}
