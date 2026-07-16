package matchrecover

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/summer/quick_match/internal/matchcore"
	"gorm.io/gorm"
)

var (
	ErrRecoveryInconsistent = errors.New("recovery inconsistent")
	ErrIncrementMissing     = errors.New("increment missing")
)

type SnapshotLoader interface {
	LoadLatest(context.Context, string) (matchcore.SnapshotState, error)
}

type IncrementProvider interface {
	EventsAfter(context.Context, string, int64) ([]IncrementEvent, error)
}

type IncrementEvent struct {
	Sequence int64
	Order    matchcore.Order
}

func RecoverWithSnapshot(ctx context.Context, db *gorm.DB, spec matchcore.SymbolSpec, loader SnapshotLoader, increments IncrementProvider) (*matchcore.Engine, error) {
	if loader == nil {
		engine, err := matchcore.NewEngine(spec)
		if err != nil {
			return nil, err
		}
		if _, err := RecoverOpenOrders(ctx, db, engine, spec.Symbol); err != nil {
			return nil, err
		}
		return engine, nil
	}

	state, err := loader.LoadLatest(ctx, spec.Symbol)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			engine, err := matchcore.NewEngine(spec)
			if err != nil {
				return nil, err
			}
			if _, err := RecoverOpenOrders(ctx, db, engine, spec.Symbol); err != nil {
				return nil, err
			}
			return engine, nil
		}
		return nil, err
	}
	engine, err := matchcore.NewEngineFromSnapshot(spec, state)
	if err != nil {
		return nil, err
	}
	if increments != nil {
		if err := replayIncrements(ctx, engine, increments, spec.Symbol, state.Sequence); err != nil {
			return nil, err
		}
	}
	if db != nil {
		if err := CompareOpenOrders(ctx, db, engine, spec.Symbol); err != nil {
			return nil, err
		}
	}
	return engine, nil
}

func replayIncrements(ctx context.Context, engine *matchcore.Engine, provider IncrementProvider, symbol string, fromSequence int64) error {
	events, err := provider.EventsAfter(ctx, symbol, fromSequence)
	if err != nil {
		return err
	}
	sort.Slice(events, func(i, j int) bool { return events[i].Sequence < events[j].Sequence })
	last := fromSequence
	for _, event := range events {
		if event.Sequence <= last {
			continue
		}
		if event.Sequence != last+1 {
			return fmt.Errorf("%w: got sequence %d after %d", ErrIncrementMissing, event.Sequence, last)
		}
		if _, err := engine.Process(event.Order); err != nil {
			return err
		}
		engine.SetSequence(event.Sequence)
		last = event.Sequence
	}
	return nil
}
