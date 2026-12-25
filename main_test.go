package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, dir, name, text string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func call(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var b strings.Builder
	code, err := run(args, &b)
	if err != nil {
		b.WriteString(err.Error())
	}
	return code, b.String()
}

func TestPredict(t *testing.T) {
	trace := write(t, t.TempDir(), "t.csv", "at_ms,cpu_ms\n5000,120\n5500,120\n")
	base := []string{"predict", "--trace", trace, "--threads", "2", "--split", "2", "--limit", "0.4"}
	code, out := call(t, append(base, "--target-p99", "150")...)
	// By hand: 220 ms at 0.4 CPU, 60 ms with no limit.
	for _, want := range []string{"this limit: 0.4 CPU                   220 ms    220 ms", "no limit                               60 ms     60 ms", "1 thread"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	// By hand: 0.6 CPU gives 60 ms in the first 30 ms and the other 60 from 100 to 130 ms.
	// 0.5 CPU needs a third period: 210 ms.
	// The 2x margin asks for 75 ms: 1.0 CPU gives 110 ms, and 1.2 CPU never throttles 120 ms of work.
	// 1.1 CPU gives 110 ms of work in 55 ms and the last 10 ms from 100 to 105 ms.
	if !strings.Contains(out, "without burst                        0.6 CPU   1.2 CPU") || code != 1 {
		t.Errorf("exit %d, want 1, 0.6 CPU and 1.2 CPU in:\n%s", code, out)
	}
	if !strings.Contains(out, "In 37 of 41 real runs of 11 settings, p99 was higher than predicted") {
		t.Errorf("the measured error is missing:\n%s", out)
	}
	for target, want := range map[string]int{"439": 1, "440": 0} { // 220 ms with the 2x margin
		if code, _ = call(t, append(base, "--target-p99", target)...); code != want {
			t.Errorf("exit %d for a target of %s ms, want %d", code, target, want)
		}
	}
}

func TestOverloadIsSaid(t *testing.T) {
	code, out := call(t, "predict", "--cpu-ms", "100", "--rps", "6", "--limit", "0.5", "--for", "30s")
	if code != 1 || !strings.Contains(out, "this limit: 0.5 CPU                cannot keep up") {
		t.Errorf("exit %d:\n%s", code, out)
	}
	if code, out = call(t, "predict", "--cpu-ms", "100", "--rps", "20", "--limit", "0.5"); code != 2 || !strings.Contains(out, "with or without a limit") {
		t.Errorf("exit %d: %s", code, out)
	}
}

// steady writes a trace with cpu ms of work every gap ms, up to the last arrival.
func steady(t *testing.T, gap, last, cpu int) string {
	t.Helper()
	var b strings.Builder
	for at := 0; at <= last; at += gap {
		fmt.Fprintf(&b, "%d,%d\n", at, cpu)
	}
	return write(t, t.TempDir(), "steady.csv", b.String())
}

const arrivesFaster = "* over this trace, work arrives faster than it can run"

// 90 ms of work every 100 ms for 5 s needs 0.9 CPU. A trace ends, so its times are real numbers, but
// a limit of 0.5 CPU must not pass or be recommended.
func TestOverloadedTraceIsSaid(t *testing.T) {
	code, out := call(t, "predict", "--trace", steady(t, 100, 5000, 90), "--limit", "0.5", "--target-p99", "50000")
	if code != 1 || !strings.Contains(out, arrivesFaster) || strings.Contains(out, "only grows") {
		t.Errorf("exit %d, want 1 and a warning about this trace:\n%s", code, out)
	}
	if !strings.Contains(out, "without burst                        1.0 CPU   1.0 CPU") {
		t.Errorf("want 1.0 CPU, the first limit that keeps up:\n%s", out)
	}
	if strings.Contains(strings.Split(out, "no limit")[1][:50], "*") {
		t.Errorf("no limit keeps up, but has a warning:\n%s", out)
	}
}

// One long request and a short one 1.2 s later end easily: 1500 ms, and 300 + 10 ms.
func TestACrowdInATraceIsAnswered(t *testing.T) {
	crowd := write(t, t.TempDir(), "crowd.csv", "0,1500\n1200,10\n")
	code, out := call(t, "predict", "--trace", crowd, "--limit", "2")
	if code != 0 || !strings.Contains(out, "310 ms   1500 ms   0%") || !strings.Contains(out, arrivesFaster) {
		t.Errorf("exit %d:\n%s", code, out)
	}
	// With 4 threads and 1 CPU, both still end in time. The crowd is over, so the limit can be recommended.
	code, out = call(t, "predict", "--trace", crowd, "--threads", "4", "--limit", "1", "--target-p99", "3200")
	if code != 0 || !strings.Contains(out, "without burst                        0.5 CPU   1.0 CPU") {
		t.Errorf("exit %d:\n%s", code, out)
	}
}

// 90 ms of work every 10 ms for 0.9 s needs 9 CPUs.
func TestOverloadInAShortTraceIsSaid(t *testing.T) {
	if code, out := call(t, "predict", "--trace", steady(t, 10, 900, 90), "--limit", "0.5"); code != 0 || !strings.Contains(out, arrivesFaster) {
		t.Errorf("exit %d:\n%s", code, out)
	}
	// Three requests within 2 ms are one crowd, not a rate.
	if _, out := call(t, "predict", "--trace", steady(t, 1, 2, 10), "--threads", "4", "--limit", "0.5"); strings.Contains(out, "*") {
		t.Errorf("a warning without a reason:\n%s", out)
	}
}

// No limit gives 120 ms of work on two threads 60 ms. A target of 100 ms with the margin wants 50 ms.
func TestNoneIsExplained(t *testing.T) {
	trace := write(t, t.TempDir(), "t.csv", "0,120\n500,120\n")
	_, out := call(t, "predict", "--trace", trace, "--threads", "2", "--split", "2", "--limit", "1.2", "--target-p99", "100")
	if !strings.Contains(out, "with the margin, a predicted p99 has to be 50 ms or less.\nIt is 60 ms with this limit, 60 ms with no limit") {
		t.Errorf("none is not explained:\n%s", out)
	}
}

func TestTraceHeaders(t *testing.T) {
	for _, head := range []string{"", "at_ms,cpu_ms\n", "arrival_ms,cpu_ms\n", "\ufeffarrival_ms,cpu_ms\r\n", "\ufeff"} {
		if reqs, err := parseTrace(head + "5,1\n7,2\n"); err != nil || len(reqs) != 2 || reqs[1] != (Request{2 * msec, 2 * msec}) {
			t.Errorf("header %q: %v %v", head, reqs, err)
		}
	}
}

func TestBadInputIsRefused(t *testing.T) {
	dir := t.TempDir()
	work := []string{"predict", "--cpu-ms", "10", "--rps", "1"}
	for _, c := range []struct {
		want string
		args []string
	}{
		{"--limit is missing", work},
		{"kernel refuses", append(work, "--limit", "0.001")},
		{"--burst-ms must be", append(work, "--limit", "0.5", "--burst-ms", "51")},
		{"--burst-ms must be", append(work, "--limit", "0.5", "--burst-ms", "18446744073709552")},
		{"--for must be", append(work, "--limit", "0.5", "--for", "0s")},
		{"--period-ms must be", append(work, "--limit", "0.5", "--period-ms", "2000")},
		{"--split must be", append(work, "--limit", "1", "--split", "2")},
		{"must not be negative", []string{"predict", "--cpu-ms", "NaN", "--rps", "1", "--limit", "1"}},
		{"must not be negative", []string{"predict", "--cpu-ms", "1", "--rps", "-1", "--limit", "1"}},
		{"describe the work", []string{"predict", "--limit", "1"}},
		{"unknown command", []string{"guess"}},
		{"line 2", []string{"predict", "--limit", "1", "--trace", write(t, dir, "a", "1,5\n2;5\n")}},
		{"line 1", []string{"predict", "--limit", "1", "--trace", write(t, dir, "b", "1,0\n")}},
		{"no requests", []string{"predict", "--limit", "1", "--trace", write(t, dir, "c", "\n")}},
		{"24 hours", []string{"predict", "--limit", "1", "--trace", write(t, dir, "d", "0,5\n1e10,5\n")}},
		{"use one or the other", append(work, "--limit", "1", "--trace", "x")},
	} {
		if code, out := call(t, c.args...); code != 2 || !strings.Contains(out, c.want) {
			t.Errorf("%v: exit %d, want 2 and %q, got %q", c.args, code, c.want, out)
		}
	}
}

const statText = "usage_usec 100\nuser_usec 60\nsystem_usec 40\nnr_periods 7\nnr_throttled 3\nthrottled_usec 55\nnr_bursts 0\n"

func TestCgroupFiles(t *testing.T) {
	if c, err := parseCounters(statText); err != nil || c != (Counters{100, 7, 3, 55}) {
		t.Errorf("%v %v", c, err)
	}
	if _, err := parseCounters("usage_usec 100\n"); err == nil {
		t.Error("a cpu.stat without quota counters was accepted")
	}
	if l, err := parseLimit("50000 100000\n", "20000\n"); err != nil || l != (Limit{50000, 100000, 20000}) {
		t.Errorf("%v %v", l, err)
	}
	if l, err := parseLimit("max 100000\n", ""); err != nil || l != (Limit{0, 100000, 0}) {
		t.Errorf("%v %v", l, err)
	}
	for _, bad := range []string{"", "5", "x 100000", "50000 0", "-1 100000"} {
		if _, err := parseLimit(bad, ""); err == nil {
			t.Errorf("cpu.max %q was accepted", bad)
		}
	}
}

func TestCheckNeedsALimitAndRealActivity(t *testing.T) {
	dir := t.TempDir()
	args := []string{"check", "--cgroup", dir, "--rps", "5", "--for", "1s"}
	write(t, dir, "cpu.stat", statText)
	write(t, dir, "cpu.max", "max 100000\n")
	if code, out := call(t, args...); code != 2 || !strings.Contains(out, "no CPU limit") {
		t.Errorf("exit %d: %s", code, out)
	}
	write(t, dir, "cpu.max", "50000 100000\n")
	if code, out := call(t, args...); code != 2 || !strings.Contains(out, "used no CPU") {
		t.Errorf("exit %d: %s", code, out)
	}
}

func TestVerdict(t *testing.T) {
	model := Outcome{Periods: 1000, Throttled: 400}
	for _, c := range []struct {
		periods, throttled int64
		code               int
		want               string
	}{{100, 45, 0, "close"}, {100, 30, 0, "close"}, {100, 29, 1, "not close"}, {100, 51, 1, "not close"}, {49, 20, 1, "undecided"}} {
		var b strings.Builder
		if code := verdict(&b, Counters{Periods: c.periods, Throttled: c.throttled}, model); code != c.code || !strings.Contains(b.String(), "\nthrottling: "+c.want) {
			t.Errorf("%v: exit %d\n%s", c, code, b.String())
		}
	}
}

func TestLatencyVerdict(t *testing.T) {
	for _, c := range []struct {
		real, model int64
		code        int
		want        string
	}{{1000, 800, 0, "p99: close, the real one is 1.2 times"}, {1000, 790, 1, "p99: not close"}, {1000, 1210, 1, "p99: not close"}, {1653, 223, 1, "not close, the real one is 7.4 times"}} {
		var b strings.Builder
		if code := latencyVerdict(&b, c.real, c.model); code != c.code || !strings.Contains(b.String(), c.want) {
			t.Errorf("%v: exit %d %s", c, code, b.String())
		}
	}
}

// The counters move while check waits, as they would for a running service.
func TestCheckSaysWhatItDoesNotJudge(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "cpu.max", "50000 100000\n")
	write(t, dir, "cpu.stat", "usage_usec 0\nnr_periods 0\nnr_throttled 0\nthrottled_usec 0\n")
	next := filepath.Join(dir, "next")
	write(t, dir, "next", "usage_usec 240000\nnr_periods 100\nnr_throttled 45\nthrottled_usec 9\n")
	go func() {
		time.Sleep(200 * time.Millisecond)
		_ = os.Rename(next, filepath.Join(dir, "cpu.stat"))
	}()
	code, out := call(t, "check", "--cgroup", dir, "--rps", "4", "--cpu-ms", "60", "--threads", "2", "--for", "1s")
	if code != 0 || !strings.Contains(out, "throttling: close") || !strings.Contains(out, "response times: not judged") {
		t.Errorf("exit %d:\n%s", code, out)
	}
}
