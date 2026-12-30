package workspace

import (
	"runtime"
	"sync"
)

// mapParallel returns the result of f for every item, in the order of items. It
// runs f at the same time for as many items as there are processors, for an f
// that waits for git processes.
func mapParallel[T, R any](items []T, f func(T) R) []R {
	results := make([]R, len(items))
	slots := make(chan struct{}, runtime.GOMAXPROCS(0))
	var wg sync.WaitGroup

	for i, item := range items {
		slots <- struct{}{}

		wg.Go(func() {
			results[i] = f(item)
			<-slots
		})
	}

	wg.Wait()

	return results
}
