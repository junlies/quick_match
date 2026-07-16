package runtimekit

import (
	"sync"
	"testing"
	"time"
)

func TestRecoverCapturesPanicReport(t *testing.T) {
	var report PanicReport
	called := false

	Recover(func() {
		panic("boom")
	}, func(got PanicReport) {
		called = true
		report = got
	})

	if !called {
		t.Fatal("handler was not called")
	}
	if report.Value != "boom" {
		t.Fatalf("panic value = %#v, want boom", report.Value)
	}
	if len(report.Stack) == 0 {
		t.Fatal("stack is empty")
	}
}

func TestRecoverDoesNotCallHandlerWithoutPanic(t *testing.T) {
	called := false
	Recover(func() {}, func(PanicReport) {
		called = true
	})
	if called {
		t.Fatal("handler should not be called without panic")
	}
}

func TestGoRecoverMarksWaitGroupDone(t *testing.T) {
	var wg sync.WaitGroup
	wg.Add(1)

	var report PanicReport
	GoRecover(&wg, func() {
		panic("worker failed")
	}, func(got PanicReport) {
		report = got
	})

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("WaitGroup was not marked done")
	}

	if report.Value != "worker failed" {
		t.Fatalf("panic value = %#v, want worker failed", report.Value)
	}
}
