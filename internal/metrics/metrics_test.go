package metrics

import "testing"

func TestMemoryRecorderRecordsCountersAndObservations(t *testing.T) {
	recorder := NewMemoryRecorder()
	recorder.Inc("order.requests", Labels{"symbol": "BTC-USDT"})
	recorder.Observe("order.latency_ms", 12, Labels{"symbol": "BTC-USDT"})

	if len(recorder.Counters) != 1 {
		t.Fatalf("counters = %+v", recorder.Counters)
	}
	if len(recorder.Observations) != 1 {
		t.Fatalf("observations = %+v", recorder.Observations)
	}
}
