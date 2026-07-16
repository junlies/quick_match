package runtimekit

import (
	"runtime/debug"
	"sync"
)

type PanicReport struct {
	Value any
	Stack []byte
}

func Recover(fn func(), handler func(PanicReport)) {
	defer func() {
		if value := recover(); value != nil && handler != nil {
			handler(PanicReport{
				Value: value,
				Stack: debug.Stack(),
			})
		}
	}()

	fn()
}

func GoRecover(wg *sync.WaitGroup, fn func(), handler func(PanicReport)) {
	go func() {
		if wg != nil {
			defer wg.Done()
		}
		Recover(fn, handler)
	}()
}
