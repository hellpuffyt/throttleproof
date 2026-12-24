package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	if !strings.Contains(out, "without burst                    0.6 CPU") || code != 1 {
		t.Errorf("exit %d, want 1 and 0.6 CPU in:\n%s", code, out)
	}
	if code, _ = call(t, append(base, "--target-p99", "250")...); code != 0 {
		t.Errorf("exit %d for a target that is met", code)
	}
}

func TestOverloadIsSaid(t *testing.T) {
	code, out := call(t, "predict", "--cpu-ms", "100", "--rps", "6", "--limit", "0.5", "--for", "30s")
	if code != 0 || !strings.Contains(out, "this limit: 0.5 CPU                cannot keep up") {
		t.Errorf("exit %d:\n%s", code, out)
	}
	if code, out = call(t, "predict", "--cpu-ms", "100", "--rps", "20", "--limit", "0.5"); code != 2 || !strings.Contains(out, "with or without a limit") {
		t.Errorf("exit %d: %s", code, out)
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
		if code := verdict(&b, Counters{Periods: c.periods, Throttled: c.throttled}, model); code != c.code || !strings.Contains(b.String(), "\n"+c.want) {
			t.Errorf("%v: exit %d\n%s", c, code, b.String())
		}
	}
}
