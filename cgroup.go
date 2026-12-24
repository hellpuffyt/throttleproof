package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Counters are the fields of cpu.stat that the model also produces.
type Counters struct {
	Usage, Periods, Throttled, ThrottledTime int64
}

func (a Counters) since(b Counters) Counters {
	return Counters{a.Usage - b.Usage, a.Periods - b.Periods, a.Throttled - b.Throttled, a.ThrottledTime - b.ThrottledTime}
}

func readCounters(dir string) (Counters, error) {
	data, err := os.ReadFile(filepath.Join(dir, "cpu.stat"))
	if err != nil {
		return Counters{}, err
	}
	return parseCounters(string(data))
}

func parseCounters(text string) (Counters, error) {
	m := map[string]int64{}
	for line := range strings.Lines(text) {
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		n, err := strconv.ParseInt(f[1], 10, 64)
		if err != nil {
			return Counters{}, fmt.Errorf("cpu.stat: %q is not a number", f[1])
		}
		m[f[0]] = n
	}
	for _, k := range []string{"usage_usec", "nr_periods", "nr_throttled", "throttled_usec"} {
		if _, ok := m[k]; !ok {
			return Counters{}, fmt.Errorf("cpu.stat has no %s: is this a cgroup v2 group with the cpu controller?", k)
		}
	}
	return Counters{m["usage_usec"], m["nr_periods"], m["nr_throttled"], m["throttled_usec"]}, nil
}

func readLimit(dir string) (Limit, error) {
	data, err := os.ReadFile(filepath.Join(dir, "cpu.max"))
	if err != nil {
		return Limit{}, err
	}
	burst, err := os.ReadFile(filepath.Join(dir, "cpu.max.burst"))
	if err != nil && !os.IsNotExist(err) { // kernels before 5.14 have no burst
		return Limit{}, err
	}
	return parseLimit(string(data), string(burst))
}

func parseLimit(limit, burst string) (Limit, error) {
	f := strings.Fields(limit)
	if len(f) != 2 {
		return Limit{}, fmt.Errorf("cpu.max: want two fields, got %q", limit)
	}
	period, err := strconv.ParseInt(f[1], 10, 64)
	if err != nil || period <= 0 {
		return Limit{}, fmt.Errorf("cpu.max: bad period %q", f[1])
	}
	l := Limit{Period: period}
	if f[0] != "max" {
		if l.Quota, err = strconv.ParseInt(f[0], 10, 64); err != nil || l.Quota <= 0 {
			return Limit{}, fmt.Errorf("cpu.max: bad quota %q", f[0])
		}
	}
	if b := strings.TrimSpace(burst); b != "" {
		if l.Burst, err = strconv.ParseInt(b, 10, 64); err != nil || l.Burst < 0 {
			return Limit{}, fmt.Errorf("cpu.max.burst: bad value %q", b)
		}
	}
	return l, nil
}
