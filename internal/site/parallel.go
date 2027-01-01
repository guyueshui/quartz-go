package site

import "sync"

// parallelFor runs fn(0) through fn(n-1) on a bounded worker pool and returns
// once every call has finished. Callers index into pre-allocated slices, so the
// results stay in input order regardless of completion order.
func parallelFor(n int, fn func(i int)) {
	sem := make(chan struct{}, workerCount())
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			fn(i)
		}(i)
	}
	wg.Wait()
}
