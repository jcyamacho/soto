package workspace

import (
	"runtime"
	"sync"
)

// mapParallel returns the result of f for every item, in the order of items. It
// runs f at the same time for as many items as there are processors, for an f
// that waits for git processes on this computer.
func mapParallel[T, R any](items []T, f func(T) R) []R {
	return mapLimited(items, runtime.GOMAXPROCS(0), f)
}

// mapAtOnce is mapParallel for an f that waits for a remote. It runs f for all
// items at the same time, so that several unreachable remotes take no longer
// than one.
func mapAtOnce[T, R any](items []T, f func(T) R) []R {
	return mapLimited(items, len(items), f)
}

func mapLimited[T, R any](items []T, limit int, f func(T) R) []R {
	results := make([]R, len(items))
	slots := make(chan struct{}, limit)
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
