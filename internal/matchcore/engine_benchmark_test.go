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

func BenchmarkProcessRealtimeAscendingSamePriceInserts(b *testing.B) {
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
			Price:    100,
			Quantity: 1,
		})
		if err != nil {
			b.Fatalf("Process() error = %v", err)
		}
	}
}

func BenchmarkProcessRecoveryOutOfOrderSamePriceInserts(b *testing.B) {
	const window = 1024

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		engine, err := NewEngine(benchmarkSpec())
		if err != nil {
			b.Fatalf("NewEngine() error = %v", err)
		}

		for id := window; id > 0; id-- {
			_, err := engine.Process(Order{
				ID:       int64(id),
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

func BenchmarkProcessMultiPriceDeepBookInserts(b *testing.B) {
	const levels = 128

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
			Price:    int64(1000 - i%levels),
			Quantity: 1,
		})
		if err != nil {
			b.Fatalf("Process() error = %v", err)
		}
	}
}

func BenchmarkProcessDeepBookCrossingOrders(b *testing.B) {
	const (
		levels       = 128
		initialDepth = 8192
	)

	engine, err := NewEngine(benchmarkSpec())
	if err != nil {
		b.Fatalf("NewEngine() error = %v", err)
	}

	nextID := int64(1)
	for i := 0; i < initialDepth; i++ {
		if _, err := engine.Process(Order{
			ID:       nextID,
			Symbol:   "BTC-USDT",
			Side:     SideSell,
			Price:    int64(1000 + i%levels),
			Quantity: 1,
		}); err != nil {
			b.Fatalf("seed Process() error = %v", err)
		}
		nextID++
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_, err := engine.Process(Order{
			ID:       nextID,
			Symbol:   "BTC-USDT",
			Side:     SideSell,
			Price:    int64(1000 + i%levels),
			Quantity: 1,
		})
		if err != nil {
			b.Fatalf("maker Process() error = %v", err)
		}
		nextID++

		result, err := engine.Process(Order{
			ID:       nextID,
			Symbol:   "BTC-USDT",
			Side:     SideBuy,
			Price:    2000,
			Quantity: 1,
		})
		if err != nil {
			b.Fatalf("taker Process() error = %v", err)
		}
		if len(result.Deals) != 1 {
			b.Fatalf("deals len = %d, want 1", len(result.Deals))
		}
		nextID++
	}
}

func BenchmarkProcessBatchMixedWorkload(b *testing.B) {
	const batchSize = 256

	engine, err := NewEngine(benchmarkSpec())
	if err != nil {
		b.Fatalf("NewEngine() error = %v", err)
	}

	nextID := int64(1)
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		for j := 0; j < batchSize; j++ {
			side := SideSell
			price := int64(100)
			if j%2 == 1 {
				side = SideBuy
			}

			if _, err := engine.Process(Order{
				ID:       nextID,
				Symbol:   "BTC-USDT",
				Side:     side,
				Price:    price,
				Quantity: 1,
			}); err != nil {
				b.Fatalf("Process() error = %v", err)
			}
			nextID++
		}
	}
}

func BenchmarkProcessSingleTakerManyDeals(b *testing.B) {
	const dealCount = 64

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		engine, err := NewEngine(benchmarkSpec())
		if err != nil {
			b.Fatalf("NewEngine() error = %v", err)
		}

		baseID := int64(i*(dealCount+1) + 1)
		for j := 0; j < dealCount; j++ {
			if _, err := engine.Process(Order{
				ID:       baseID + int64(j),
				Symbol:   "BTC-USDT",
				Side:     SideSell,
				Price:    100,
				Quantity: 1,
			}); err != nil {
				b.Fatalf("maker Process() error = %v", err)
			}
		}

		result, err := engine.Process(Order{
			ID:       baseID + dealCount,
			Symbol:   "BTC-USDT",
			Side:     SideBuy,
			Price:    100,
			Quantity: dealCount,
		})
		if err != nil {
			b.Fatalf("taker Process() error = %v", err)
		}
		if len(result.Deals) != dealCount {
			b.Fatalf("deals len = %d, want %d", len(result.Deals), dealCount)
		}
	}
}
