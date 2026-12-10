package scanner

import (
	"errors"
	"fmt"
	"sync"
	"testing"
)

func TestFirstErrorConcurrentSetAndGet(t *testing.T) {
	var got firstError
	const workers = 100

	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		i := i
		go func() {
			defer wg.Done()
			got.set(fmt.Errorf("worker %d: %w", i, errors.New("failed")))
			_ = got.get()
		}()
	}
	wg.Wait()

	if err := got.get(); err == nil {
		t.Fatal("expected a worker error")
	}
}

func TestFirstErrorKeepsFirstValue(t *testing.T) {
	var got firstError
	first := errors.New("first")
	second := errors.New("second")

	got.set(nil)
	got.set(first)
	got.set(second)

	if err := got.get(); err != first {
		t.Fatalf("get() = %v, want first error %v", err, first)
	}
}
