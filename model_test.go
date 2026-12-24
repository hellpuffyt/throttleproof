package main

import (
	"slices"
	"testing"
)

func at(ms ...int64) []Request { // pairs of arrival and CPU time in ms
	var r []Request
	for p := range slices.Chunk(ms, 2) {
		r = append(r, Request{p[0] * msec, p[1] * msec})
	}
	return r
}

func quota(q, p, b int64) Limit { return Limit{q * msec, p * msec, b * msec} }

// Each answer below was worked out by hand from the kernel's rules, before running the model.
func TestHandCalculated(t *testing.T) {
	for _, c := range []struct {
		name               string
		reqs               []Request
		shape              Shape
		limit              Limit
		latency            []int64 // ms
		periods, throttled int64
	}{
		{"no limit, shared by two threads", at(0, 120), Shape{2, 2, 2}, Limit{}, []int64{60}, 0, 0},
		{"one thread: 50 now, 50 at 100, 20 at 200", at(0, 120), Shape{1, 1, 1}, quota(50, 100, 0), []int64{220}, 2, 2},
		{"two threads empty 40 ms in 20 ms", at(0, 120), Shape{2, 2, 2}, quota(40, 100, 0), []int64{220}, 2, 2},
		{"one thread of the same work is no slower", at(0, 120), Shape{1, 1, 2}, quota(40, 100, 0), []int64{240}, 2, 2},
		{"a limit that covers the threads", at(0, 500), Shape{2, 2, 2}, quota(200, 100, 0), []int64{250}, 2, 0},
		{"late arrival waits for the refill, not a full period", at(0, 50, 70, 10), Shape{1, 1, 1}, quota(50, 100, 0), []int64{50, 40}, 1, 1},
		{"short period, long work", at(0, 60), Shape{1, 1, 1}, quota(5, 10, 0), []int64{115}, 11, 11},
		{"no burst: 40 at 250, 40 at 300, 40 at 400", at(0, 10, 250, 120), Shape{2, 2, 2}, quota(40, 100, 0), []int64{5, 170}, 4, 2},
		{"burst: 80 saved, 40 at 300", at(0, 10, 250, 120), Shape{2, 2, 2}, quota(40, 100, 40), []int64{5, 70}, 3, 1},
		{"the kernel stops counting in the second idle period", at(0, 10, 950, 10), Shape{1, 1, 1}, quota(50, 100, 0), []int64{10, 10}, 2, 0},
		{"queue for one worker", at(0, 30, 0, 30), Shape{1, 1, 2}, Limit{}, []int64{30, 60}, 0, 0},
		{"two threads share one CPU", at(0, 30, 0, 30), Shape{2, 1, 1}, Limit{}, []int64{57, 60}, 0, 0},
		{"queued parts start as soon as a worker is free", at(0, 10, 0, 10, 1000, 10), Shape{1, 1, 1}, Limit{}, []int64{10, 20, 10}, 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := Simulate(c.reqs, c.shape, c.limit)
			if len(out.Latency) != len(c.latency) {
				t.Fatalf("%d requests finished, want %d", len(out.Latency), len(c.latency))
			}
			for i, want := range c.latency {
				if got := out.Latency[i]; got < want*msec-step || got > want*msec+step {
					t.Errorf("request %d took %s, want %d ms", i, ms(got), want)
				}
			}
			if out.Periods != c.periods || out.Throttled != c.throttled {
				t.Errorf("%d of %d periods throttled, want %d of %d", out.Throttled, out.Periods, c.throttled, c.periods)
			}
		})
	}
}

// Unused time on one CPU goes back to the pool, except 1 ms.
func TestIdleCPUHandsBackItsSlice(t *testing.T) {
	// Both CPUs take 5 of the 12 ms. The short request leaves 4 and hands 3 back,
	// so the long one gets 11 - 1 = 10 ms in this period: 5 + 2 + 3.
	out := Simulate(at(0, 1, 0, 14), Shape{2, 1, 2}, quota(12, 100, 0))
	if got := out.Latency[1]; got != 104*msec {
		t.Errorf("took %s, want 104 ms", ms(got))
	}
}

// Two short requests hand back 2.8 ms each while the long one is throttled. That is more than a
// slice, so the long one goes on at once instead of waiting for the next period.
func TestReturnedTimeWakesAThrottledCPU(t *testing.T) {
	reqs := []Request{{0, 14 * msec}, {4 * msec, 1200}, {4 * msec, 1200}}
	out := Simulate(reqs, Shape{3, 1, 3}, quota(15, 100, 0))
	if got := out.Latency[0]; got != 103400 { // 5 + 5.6 ms in the first period, 3.4 ms in the second
		t.Errorf("took %s, want 103.4 ms", ms(got))
	}
}

func TestNoWorkIsLostAndNoQuotaIsInvented(t *testing.T) {
	reqs := poisson(8, 35*msec, 120*second, 7)
	for _, s := range []Shape{{1, 1, 1}, {4, 1, 2}, {4, 4, 4}, {16, 2, 8}} {
		for _, l := range []Limit{quota(40, 100, 0), quota(40, 100, 40), quota(4, 10, 0), {}} {
			out := Simulate(reqs, s, l)
			if out.Unfinished != 0 || out.Usage != int64(len(reqs))*35*msec {
				t.Errorf("%v %v: %d unfinished, usage %d", s, l, out.Unfinished, out.Usage)
			}
			if out.Throttled > out.Periods {
				t.Errorf("%v %v: more throttled periods than periods", s, l)
			}
			if l.Quota > 0 && out.Usage > (out.Periods+1)*l.Quota+l.Burst+int64(s.CPUs)*keep {
				t.Errorf("%v %v: used %d in %d periods", s, l, out.Usage, out.Periods)
			}
			free := Simulate(reqs, s, Limit{})
			if quantile(out.Latency, 0.5) < quantile(free.Latency, 0.5) {
				t.Errorf("%v %v: faster with a limit than without", s, l)
			}
		}
	}
}

func TestQuantileIsAValueThatOccurred(t *testing.T) {
	v := []int64{40, 10, 30, 20}
	for q, want := range map[float64]int64{0: 10, 0.5: 20, 0.51: 30, 0.99: 40, 1: 40} {
		if got := quantile(v, q); got != want {
			t.Errorf("quantile %g is %d, want %d", q, got, want)
		}
	}
}
