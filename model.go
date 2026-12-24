package main

// The model follows the documented rules of CFS bandwidth control:
// https://docs.kernel.org/scheduler/sched-bwc.html
// All times are in microseconds.

const (
	msec       = int64(1000)
	second     = 1000 * msec
	step       = 100         // length of one simulated step
	slice      = 5 * msec    // what a CPU takes from the group's pool at once
	keep       = 1 * msec    // what an idle CPU keeps when it hands the rest back
	timeslice  = 3 * msec    // how long threads that share a CPU run in turn
	drainLimit = 60 * second // stop waiting for unfinished requests after this
)

// Limit is one CPU setting to try. Quota 0 means no limit.
type Limit struct {
	Quota, Period, Burst int64
}

func (l Limit) cpus() float64 { return float64(l.Quota) / float64(l.Period) }

// Request arrives at At and needs CPU of processor time.
type Request struct {
	At, CPU int64
}

// Shape is how the program runs its requests.
type Shape struct {
	Threads int // worker threads
	Split   int // threads that share the work of one request
	CPUs    int // processors of the machine
}

// Outcome has the kernel's own counter names, so it can be compared with cpu.stat.
type Outcome struct {
	Latency       []int64 // one for each finished request, in order of arrival
	Unfinished    int
	Usage         int64
	Periods       int64
	Throttled     int64
	ThrottledTime int64
}

type task struct {
	req  int
	left int64
}

type cpu struct {
	tasks     []*task // tasks[0] runs
	turn      int64   // time tasks[0] has run in this turn
	runtime   int64   // local share of the quota
	throttled bool
}

// Simulate runs the requests, which must be in order of arrival, under one limit.
func Simulate(reqs []Request, s Shape, l Limit) Outcome {
	var out Outcome
	if len(reqs) == 0 {
		return out
	}
	limited := l.Quota > 0
	cpus := make([]cpu, min(s.CPUs, s.Threads)) // more CPUs than threads would stay empty
	pool := l.Quota
	refill := l.Period // when the pool is filled again
	timerOn, idle := false, true
	var waiting []task
	parts := make([]int, len(reqs))
	done := make([]int64, len(reqs))
	next, busy, finished := 0, 0, 0
	end := reqs[len(reqs)-1].At + drainLimit

	take := func(c *cpu) { // a CPU asks the pool for its next slice
		timerOn = true
		got := min(slice-c.runtime, pool)
		if got > 0 {
			pool -= got
			c.runtime += got
			idle = false
		}
	}
	unthrottle := func() {
		for i := range cpus {
			c := &cpus[i]
			if c.throttled && pool > 0 {
				take(c)
				c.throttled = c.runtime <= 0
			}
		}
	}
	anyThrottled := func() bool {
		for i := range cpus {
			if cpus[i].throttled {
				return true
			}
		}
		return false
	}

	for t := int64(0); finished < len(reqs) && t < end; t += step {
		for limited && t >= refill {
			refill += l.Period
			if !timerOn {
				continue
			}
			out.Periods++
			pool = min(pool+l.Quota, l.Quota+l.Burst)
			throttled := anyThrottled()
			switch {
			case throttled:
				out.Throttled++
				unthrottle()
				idle = false
			case idle:
				timerOn = false // nothing ran for a whole period: the kernel stops counting
			default:
				idle = true
			}
		}

		for next < len(reqs) && reqs[next].At <= t {
			r := reqs[next]
			parts[next] = s.Split
			for p := range s.Split {
				share := r.CPU / int64(s.Split)
				if p == 0 {
					share = r.CPU - share*int64(s.Split-1)
				}
				waiting = append(waiting, task{next, share})
			}
			next++
		}
		for busy < s.Threads && len(waiting) > 0 {
			tk := waiting[0]
			waiting = waiting[1:]
			best := 0
			for i := range cpus {
				if len(cpus[i].tasks) < len(cpus[best].tasks) {
					best = i
				}
			}
			cpus[best].tasks = append(cpus[best].tasks, &tk)
			busy++
		}
		occupied := 0
		for i := range cpus {
			if len(cpus[i].tasks) > 0 {
				occupied++
			}
		}
		for i := range cpus {
			c := &cpus[i]
			if len(c.tasks) == 0 && busy > occupied {
				steal(cpus, c)
			}
			if len(c.tasks) == 0 {
				if limited && c.runtime > keep {
					pool += c.runtime - keep
					c.runtime = keep
				}
				continue
			}
			if limited && !c.throttled && c.runtime <= 0 {
				take(c)
				c.throttled = c.runtime <= 0
			}
			if c.throttled {
				out.ThrottledTime += step
				continue
			}
			tk := c.tasks[0]
			ran := min(int64(step), tk.left)
			tk.left -= ran
			c.turn += ran
			out.Usage += ran
			if limited {
				c.runtime -= ran
			}
			if tk.left == 0 {
				c.tasks = c.tasks[1:]
				c.turn = 0
				busy--
				if parts[tk.req]--; parts[tk.req] == 0 {
					done[tk.req] = t + ran - reqs[tk.req].At
					finished++
				}
			} else if c.turn >= timeslice && len(c.tasks) > 1 {
				c.tasks = append(c.tasks[1:], tk)
				c.turn = 0
			}
		}
		if limited && pool > slice {
			unthrottle() // time handed back by idle CPUs lets a waiting CPU go on
		}
		if busy == 0 && len(waiting) == 0 && next < len(reqs) { // nothing happens before the next arrival or refill
			until := reqs[next].At
			if timerOn {
				until = min(until, refill)
			}
			t = max(t, (until+step-1)/step*step-step)
		}
	}
	for i, d := range done {
		if parts[i] == 0 && i < next {
			out.Latency = append(out.Latency, d)
		}
	}
	out.Unfinished = len(reqs) - len(out.Latency)
	return out
}

// steal moves one waiting thread from the fullest CPU to an idle one.
func steal(cpus []cpu, to *cpu) {
	from := &cpus[0]
	for i := range cpus {
		if !cpus[i].throttled && (from.throttled || len(cpus[i].tasks) > len(from.tasks)) {
			from = &cpus[i]
		}
	}
	if n := len(from.tasks); n > 1 && !from.throttled {
		to.tasks = append(to.tasks, from.tasks[n-1])
		from.tasks = from.tasks[:n-1]
	}
}
