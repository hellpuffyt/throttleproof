package main

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
)

// poisson makes requests that arrive at random, rps of them each second on average.
// The same seed always gives the same requests.
func poisson(rps float64, cpu, length int64, seed uint64) []Request {
	r := rand.New(rand.NewPCG(seed, 0))
	var reqs []Request
	for t := 0.0; ; {
		t += r.ExpFloat64() / rps * float64(second)
		if t >= float64(length) {
			return reqs
		}
		reqs = append(reqs, Request{int64(t), cpu})
	}
}

// quantile is the nearest-rank quantile: always a value that really occurred.
func quantile(v []int64, q float64) int64 {
	if len(v) == 0 {
		return 0
	}
	s := slices.Sorted(slices.Values(v))
	return s[max(0, int(math.Ceil(q*float64(len(s))))-1)]
}

// parseTrace reads one request per line: arrival time and CPU time, both in milliseconds.
func parseTrace(text string) ([]Request, error) {
	var reqs []Request
	n := 0
	for line := range strings.Lines(strings.TrimPrefix(text, "\ufeff")) {
		n++
		line = strings.TrimSpace(line)
		if line == "" || n == 1 && (line == "arrival_ms,cpu_ms" || line == "at_ms,cpu_ms") {
			continue
		}
		at, cpu, ok := strings.Cut(line, ",")
		a, err1 := strconv.ParseFloat(strings.TrimSpace(at), 64)
		c, err2 := strconv.ParseFloat(strings.TrimSpace(cpu), 64)
		if !ok || err1 != nil || err2 != nil || !(math.Abs(a) < 1e15) || !(c > 0 && c < 1e9) {
			return nil, fmt.Errorf("trace line %d: want arrival,cpu in milliseconds, got %q", n, line)
		}
		reqs = append(reqs, Request{int64(a * 1000), max(1, int64(c*1000))})
	}
	if len(reqs) == 0 {
		return nil, errors.New("the trace has no requests")
	}
	slices.SortStableFunc(reqs, func(a, b Request) int { return cmp.Compare(a.At, b.At) })
	first := reqs[0].At
	for i := range reqs {
		reqs[i].At -= first
	}
	if last := reqs[len(reqs)-1].At; last > 24*3600*second {
		return nil, errors.New("the trace is longer than 24 hours: arrival times must be in milliseconds")
	}
	return reqs, nil
}
