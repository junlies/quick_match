package snowflake

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

const (
	nodeBits     = int64(10)
	sequenceBits = int64(12)
	maxNodeID    = int64((1 << nodeBits) - 1)
	maxSequence  = int64((1 << sequenceBits) - 1)
	nodeShift    = sequenceBits
	timeShift    = nodeBits + sequenceBits
)

var (
	ErrInvalidNodeID  = errors.New("invalid node id")
	ErrClockBackwards = errors.New("clock moved backwards")
)

type Option func(*Generator)

type Generator struct {
	mu         sync.Mutex
	nodeID     int64
	epoch      time.Time
	clock      func() time.Time
	lastMillis int64
	sequence   int64
}

func NewGenerator(nodeID int64, opts ...Option) (*Generator, error) {
	if nodeID < 0 || nodeID > maxNodeID {
		return nil, fmt.Errorf("%w: must be between 0 and %d", ErrInvalidNodeID, maxNodeID)
	}

	generator := &Generator{
		nodeID:     nodeID,
		epoch:      time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		clock:      time.Now,
		lastMillis: -1,
	}
	for _, opt := range opts {
		opt(generator)
	}
	if generator.clock == nil {
		generator.clock = time.Now
	}

	return generator, nil
}

func WithEpoch(epoch time.Time) Option {
	return func(generator *Generator) {
		generator.epoch = epoch
	}
}

func WithClock(clock func() time.Time) Option {
	return func(generator *Generator) {
		generator.clock = clock
	}
}

func (g *Generator) NextID() (int64, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	nowMillis := g.currentMillis()
	if nowMillis < g.lastMillis {
		return 0, fmt.Errorf("%w: last=%d current=%d", ErrClockBackwards, g.lastMillis, nowMillis)
	}

	if nowMillis == g.lastMillis {
		g.sequence = (g.sequence + 1) & maxSequence
		if g.sequence == 0 {
			nowMillis = g.waitNextMillis(nowMillis)
			if nowMillis < g.lastMillis {
				return 0, fmt.Errorf("%w: last=%d current=%d", ErrClockBackwards, g.lastMillis, nowMillis)
			}
		}
	} else {
		g.sequence = 0
	}

	g.lastMillis = nowMillis
	return (nowMillis << timeShift) | (g.nodeID << nodeShift) | g.sequence, nil
}

func (g *Generator) currentMillis() int64 {
	return g.clock().Sub(g.epoch).Milliseconds()
}

func (g *Generator) waitNextMillis(current int64) int64 {
	next := g.currentMillis()
	for next <= current {
		time.Sleep(time.Millisecond)
		next = g.currentMillis()
	}

	return next
}
