package health

import (
	"context"
)

type Dependency interface {
	Check(context.Context) error
}

type DependencyFunc func(context.Context) error

func (f DependencyFunc) Check(ctx context.Context) error {
	return f(ctx)
}

type DependencyStatus struct {
	Name  string
	Ready bool
	Error string
}

type Status struct {
	Healthy      bool
	Ready        bool
	Dependencies []DependencyStatus
}

type Checker struct {
	initialized  bool
	dependencies map[string]Dependency
}

func NewChecker(initialized bool, dependencies map[string]Dependency) *Checker {
	return &Checker{initialized: initialized, dependencies: dependencies}
}

func (c *Checker) Health(_ context.Context) Status {
	return Status{Healthy: true, Ready: false}
}

func (c *Checker) Readiness(ctx context.Context) Status {
	status := Status{Healthy: true, Ready: c.initialized}
	for name, dependency := range c.dependencies {
		dep := DependencyStatus{Name: name, Ready: true}
		if dependency == nil {
			dep.Ready = false
			dep.Error = "dependency is nil"
		} else if err := dependency.Check(ctx); err != nil {
			dep.Ready = false
			dep.Error = err.Error()
		}
		if !dep.Ready {
			status.Ready = false
		}
		status.Dependencies = append(status.Dependencies, dep)
	}
	return status
}
