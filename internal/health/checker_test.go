package health

import (
	"context"
	"errors"
	"testing"
)

func TestCheckerHealthIsLive(t *testing.T) {
	status := NewChecker(false, nil).Health(context.Background())
	if !status.Healthy || status.Ready {
		t.Fatalf("health = %+v, want healthy and not readiness signal", status)
	}
}

func TestCheckerReadinessRequiresInitializationAndDependencies(t *testing.T) {
	status := NewChecker(true, map[string]Dependency{
		"db":    DependencyFunc(func(context.Context) error { return nil }),
		"kafka": DependencyFunc(func(context.Context) error { return errors.New("kafka unavailable") }),
		"redis": nil,
	}).Readiness(context.Background())

	if status.Ready {
		t.Fatalf("readiness = %+v, want not ready", status)
	}
	if len(status.Dependencies) != 3 {
		t.Fatalf("dependencies = %+v, want 3", status.Dependencies)
	}
}

func TestCheckerReadinessPasses(t *testing.T) {
	status := NewChecker(true, map[string]Dependency{
		"db":    DependencyFunc(func(context.Context) error { return nil }),
		"kafka": DependencyFunc(func(context.Context) error { return nil }),
		"redis": DependencyFunc(func(context.Context) error { return nil }),
	}).Readiness(context.Background())
	if !status.Ready {
		t.Fatalf("readiness = %+v, want ready", status)
	}
}
