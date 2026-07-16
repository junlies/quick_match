package metrics

import "sync"

type Labels map[string]string

type Recorder interface {
	Inc(name string, labels Labels)
	Observe(name string, value float64, labels Labels)
}

type NopRecorder struct{}

func (NopRecorder) Inc(string, Labels) {}

func (NopRecorder) Observe(string, float64, Labels) {}

type MemoryRecorder struct {
	mu           sync.Mutex
	Counters     map[string]int64
	Observations map[string][]float64
}

func NewMemoryRecorder() *MemoryRecorder {
	return &MemoryRecorder{Counters: map[string]int64{}, Observations: map[string][]float64{}}
}

func (r *MemoryRecorder) Inc(name string, labels Labels) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Counters[key(name, labels)]++
}

func (r *MemoryRecorder) Observe(name string, value float64, labels Labels) {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := key(name, labels)
	r.Observations[k] = append(r.Observations[k], value)
}

func key(name string, labels Labels) string {
	if len(labels) == 0 {
		return name
	}
	result := name
	for k, v := range labels {
		result += "|" + k + "=" + v
	}
	return result
}
