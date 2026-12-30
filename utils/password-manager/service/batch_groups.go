package service

import "sync"

const batchGroupSize = 5

// Workers never mutate the shared job. The caller alone serializes progress updates.
// A stop request drains the whole started group before preventing the next group.
func runDeviceGroups(ids []uint, execute func(uint) error, completed func(uint, error) bool) {
	type result struct {
		id  uint
		err error
	}
	for start := 0; start < len(ids); start += batchGroupSize {
		end := start + batchGroupSize
		if end > len(ids) {
			end = len(ids)
		}
		results := make(chan result, end-start)
		var ready sync.WaitGroup
		for _, id := range ids[start:end] {
			ready.Add(1)
			go func(id uint) { defer ready.Done(); results <- result{id, execute(id)} }(id)
		}
		stop := false
		for n := start; n < end; n++ {
			r := <-results
			if completed(r.id, r.err) {
				stop = true
			}
		}
		ready.Wait()
		if stop {
			return
		}
	}
}
