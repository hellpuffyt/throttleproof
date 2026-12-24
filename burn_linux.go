package main

import (
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const clockThreadCPU = 3 // CLOCK_THREAD_CPUTIME_ID

func threadCPU() int64 {
	var ts syscall.Timespec
	// The clock number and the pointer are always valid, so this call cannot fail.
	_, _, _ = syscall.RawSyscall(syscall.SYS_CLOCK_GETTIME, clockThreadCPU, uintptr(unsafe.Pointer(&ts)), 0)
	return ts.Nano() / 1000
}

// spin uses d of processor time. Time spent waiting or throttled does not count.
func spin(d int64) {
	end := threadCPU() + d
	for {
		left := end - threadCPU()
		if left <= 0 {
			return
		}
		// Look at the clock rarely: each look also makes the kernel update its quota account.
		stop := time.Now().Add(time.Duration(min(left, msec)) * time.Microsecond / 2)
		for time.Now().Before(stop) {
		}
	}
}

// burn runs the requests for real and returns the measured time of each one.
func burn(reqs []Request, s Shape) ([]int64, error) {
	debug.SetGCPercent(-1)
	runtime.GOMAXPROCS(s.Threads + 2) // Go would otherwise fit itself to the limit under test
	type part struct {
		req int
		cpu int64
	}
	work := make(chan part, len(reqs)*s.Split)
	left := make([]atomic.Int32, len(reqs))
	took := make([]int64, len(reqs))
	var wg sync.WaitGroup
	start := time.Now()
	for range s.Threads {
		wg.Go(func() {
			runtime.LockOSThread()
			for p := range work {
				spin(p.cpu)
				if left[p.req].Add(-1) == 0 {
					took[p.req] = time.Since(start).Microseconds() - reqs[p.req].At
				}
			}
		})
	}
	for i, r := range reqs {
		time.Sleep(time.Until(start.Add(time.Duration(r.At) * time.Microsecond)))
		left[i].Store(int32(s.Split))
		for range s.Split {
			work <- part{i, r.CPU / int64(s.Split)}
		}
	}
	close(work)
	wg.Wait()
	return took, nil
}
