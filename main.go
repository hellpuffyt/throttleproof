// Command throttleproof predicts what a Linux CPU limit does to response times.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"
)

const usage = `throttleproof predicts what a Linux CPU limit (cgroup quota) does to response times.

  throttleproof predict   what this limit costs, and what other limits, bursts and threads would do
  throttleproof check     compare the prediction with the kernel's counters of a running service
  throttleproof burn      run the described work for real under this container's limit, and compare.
                          It spends the container's CPU quota: not in one that serves users

Add --help to a command for its options.
`

type options struct {
	cpuMS, rps, limit, target float64
	periodMS, burstMS         int64
	shape                     Shape
	length                    time.Duration
	seed                      uint64
	trace, cgroup             string
}

func main() {
	code, err := run(os.Args[1:], os.Stdout)
	if err != nil {
		fmt.Fprintln(os.Stderr, "throttleproof:", err)
	}
	os.Exit(code)
}

// run returns 0 for yes, 1 for "the limit or the comparison failed" and 2 for "no answer".
func run(args []string, w io.Writer) (int, error) {
	if len(args) == 0 {
		fmt.Fprint(w, usage)
		return 2, nil
	}
	command := map[string]func(options, []Request, io.Writer) (int, error){
		"predict": predict, "check": check, "burn": runBurn,
	}[args[0]]
	if command == nil {
		fmt.Fprint(w, usage)
		if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
			return 0, nil
		}
		return 2, fmt.Errorf("unknown command %q", args[0])
	}
	o, err := parseOptions(args[0], args[1:], w)
	if errors.Is(err, flag.ErrHelp) {
		return 0, nil
	}
	if err != nil {
		return 2, err
	}
	var reqs []Request
	switch {
	case o.trace != "":
		text, err := os.ReadFile(o.trace)
		if err != nil {
			return 2, err
		}
		if reqs, err = parseTrace(string(text)); err != nil {
			return 2, err
		}
	case o.cpuMS > 0:
		if reqs, err = o.requests(o.length); err != nil {
			return 2, err
		}
	}
	return command(o, reqs, w)
}

func parseOptions(name string, args []string, w io.Writer) (options, error) {
	var o options
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	f.SetOutput(w)
	f.Float64Var(&o.cpuMS, "cpu-ms", 0, "CPU time of one request, in `ms`")
	f.Float64Var(&o.rps, "rps", 0, "requests per second, arriving at random")
	f.IntVar(&o.shape.Threads, "threads", 1, "worker threads")
	f.IntVar(&o.shape.Split, "split", 1, "threads that share the work of one request")
	f.IntVar(&o.shape.CPUs, "cpus", 0, "processors of the machine (default: predict: one per thread; others: this machine)")
	f.Uint64Var(&o.seed, "seed", 1, "seed of the random arrivals")
	if name != "check" {
		f.StringVar(&o.trace, "trace", "", "`file` with one request per line, arrival_ms,cpu_ms, instead of --cpu-ms and --rps")
	}
	if name == "predict" {
		f.Float64Var(&o.limit, "limit", 0, "CPU limit in `CPUs`: 0.5 is Docker's --cpus 0.5 and Kubernetes' 500m")
		f.Int64Var(&o.periodMS, "period-ms", 100, "quota period in `ms`")
		f.Int64Var(&o.burstMS, "burst-ms", 0, "burst (cpu.max.burst) in `ms`")
		f.Float64Var(&o.target, "target-p99", 0, "also find the smallest limit whose predicted p99 is at most this many `ms`")
	} else {
		f.StringVar(&o.cgroup, "cgroup", "/sys/fs/cgroup", "cgroup v2 `directory` with cpu.max and cpu.stat")
	}
	length := "30s"
	if name == "predict" {
		length = "20000 requests, but 30s to 10m"
	}
	f.DurationVar(&o.length, "for", 0, "`length` of the run (default "+length+")")
	if err := f.Parse(args); err != nil {
		return o, err
	}
	lengthSet := false
	f.Visit(func(g *flag.Flag) { lengthSet = lengthSet || g.Name == "for" })
	if !lengthSet {
		o.length = 30 * time.Second
		if name == "predict" && o.rps > 0 {
			o.length = time.Duration(min(max(20000/o.rps, 30), 600) * float64(time.Second))
		}
	}
	ok := func(v float64) bool { return v >= 0 && v < 1e6 } // also refuses NaN and Inf
	switch s := &o.shape; {
	case f.NArg() > 0:
		return o, fmt.Errorf("unexpected argument %q", f.Arg(0))
	case !ok(o.cpuMS) || !ok(o.rps) || !ok(o.limit) || !ok(o.target):
		return o, errors.New("numbers must not be negative or larger than a million")
	case o.trace != "" && (o.cpuMS > 0 || o.rps > 0):
		return o, errors.New("--trace replaces --cpu-ms and --rps: use one or the other")
	case o.trace == "" && (o.rps == 0 || o.cpuMS < 0.1 && (name != "check" || o.cpuMS != 0)):
		return o, errors.New("describe the work: --cpu-ms (at least 0.1) and --rps")
	case s.Threads < 1 || s.Threads > 1024 || s.CPUs < 0 || s.CPUs > 1024:
		return o, errors.New("--threads must be 1 to 1024 and --cpus at most 1024")
	case s.Split < 1 || s.Split > s.Threads:
		return o, errors.New("--split must be between 1 and --threads")
	case o.length < time.Second || o.length > 24*time.Hour:
		return o, errors.New("--for must be between 1s and 24h")
	}
	if o.shape.CPUs == 0 {
		o.shape.CPUs = o.shape.Threads
		if name != "predict" {
			o.shape.CPUs = runtime.NumCPU()
		}
	}
	if name == "predict" {
		l := o.asLimit()
		switch { // the kernel refuses the same values
		case o.limit == 0:
			return o, errors.New("--limit is missing, for example --limit 0.5")
		case o.periodMS < 1 || o.periodMS > 1000:
			return o, errors.New("--period-ms must be between 1 and 1000")
		case l.Quota < msec:
			return o, errors.New("the limit is less than 1 ms per period, which the kernel refuses")
		case o.burstMS < 0 || o.burstMS > l.Quota/msec: // not l.Burst, which can overflow
			return o, fmt.Errorf("--burst-ms must be between 0 and the quota, %s", ms(l.Quota))
		}
	}
	return o, nil
}

func (o options) asLimit() Limit {
	period := o.periodMS * msec
	return Limit{int64(math.Round(o.limit * float64(period))), period, o.burstMS * msec}
}

func (o options) requests(length time.Duration) ([]Request, error) {
	if o.rps*length.Seconds() > 5e6 {
		return nil, errors.New("more than 5 million requests: use a shorter --for")
	}
	reqs := poisson(o.rps, int64(o.cpuMS*1000), length.Microseconds(), o.seed)
	if len(reqs) == 0 {
		return nil, errors.New("no request arrives in this time: use a longer --for")
	}
	return reqs, nil
}

// averageUse is how many CPUs the requests keep busy from the first arrival to the last.
// It is 0 for less than a second of requests: a single crowd is not an average.
func averageUse(reqs []Request) float64 {
	last := len(reqs) - 1
	if reqs[last].At < second {
		return 0
	}
	var total int64
	for _, r := range reqs[:last] { // the last one brings its work after the measured time
		total += r.CPU
	}
	return float64(total) / float64(reqs[last].At)
}

// room is how many CPUs the work can use.
func room(s Shape, l Limit) float64 {
	r := float64(min(s.Threads, s.CPUs))
	if l.Quota > 0 {
		r = min(r, l.cpus())
	}
	return r
}

// overloaded says whether random arrivals, which never end, need more CPU than there is.
// The queue then only grows. A trace ends, so there arrivesFaster and tooSmall decide.
func (o options) overloaded(s Shape, l Limit) bool {
	return o.trace == "" && o.rps*o.cpuMS/1000 >= room(s, l)
}

// arrivesFaster says whether the work of a trace arrives faster than it can run: over the whole
// trace, and if always is set also in each half of it, so that a single crowd does not count.
func (o options) arrivesFaster(reqs []Request, s Shape, l Limit, always bool) bool {
	end := reqs[len(reqs)-1].At
	if o.trace == "" || end < 2*o.periodMS*msec { // within a few periods there is no rate yet
		return false
	}
	var early, late int64
	for _, r := range reqs[:len(reqs)-1] {
		if r.At < end/2 {
			early += r.CPU
		} else {
			late += r.CPU
		}
	}
	can := room(s, l) * float64(end)
	if always {
		return float64(min(early, late)) >= can/2
	}
	return float64(early+late) >= can
}

// tooSmall says whether the limit, and not the machine, is why a trace cannot keep up.
func (o options) tooSmall(reqs []Request, s Shape, l Limit) bool {
	return o.arrivesFaster(reqs, s, l, true) && !o.arrivesFaster(reqs, s, Limit{}, true)
}

// margin is for advice only and does not touch the model: in 33 of the 41 published runs, but only
// 5 of 10 on an overloaded machine, the real p99 was at most this many times the predicted one.
const margin = 2

const caution = `
These are predictions. In 37 of 41 real runs of 11 settings, p99 was higher than predicted:
1.1 to 2.1 times in the median of each set, and 18.6 times at worst. See docs/validation.md.
`

func predict(o options, reqs []Request, w io.Writer) (int, error) {
	l, s := o.asLimit(), o.shape
	if o.overloaded(s, Limit{}) {
		return 2, fmt.Errorf("the work needs %.2f CPUs, more than %d threads on %d CPUs have, with or without a limit",
			o.rps*o.cpuMS/1000, s.Threads, s.CPUs)
	}
	if o.trace == "" {
		fmt.Fprintf(w, "%g ms of CPU per request, %g requests/s, ", o.cpuMS, o.rps)
	} else {
		fmt.Fprintf(w, "%d requests from the trace, ", len(reqs))
	}
	fmt.Fprintf(w, "%s, %d for each request\n", count(s.Threads, "thread"), s.Split)
	if use := averageUse(reqs); use > 0 {
		fmt.Fprintf(w, "average use: %.2f CPU, %.0f%% of the limit\n", use, 100*use/l.cpus())
	}
	fmt.Fprintf(w, "\n%-34s %9s %9s   %s\n", "", "p50", "p99", "throttled periods")

	star := false
	row := func(name string, s Shape, l Limit) int64 {
		out := Simulate(reqs, s, l)
		switch {
		case o.overloaded(s, l):
			fmt.Fprintf(w, "%-34s %s\n", name, "cannot keep up: the queue only grows")
			return math.MaxInt64
		case out.Unfinished > 0:
			fmt.Fprintf(w, "%-34s not finished %s after the last arrival\n", name, time.Duration(drainLimit)*time.Microsecond)
			return math.MaxInt64
		}
		mark := ""
		if o.arrivesFaster(reqs, s, l, false) {
			star, mark = true, " *"
		}
		p99 := quantile(out.Latency, 0.99)
		fmt.Fprintf(w, "%-34s %9s %9s   %.0f%%%s\n", name, ms(quantile(out.Latency, 0.5)), ms(p99), share(out.Throttled, out.Periods), mark)
		return p99
	}
	name := fmt.Sprintf("%g CPU", o.limit)
	yours := name
	if l.Period != 100*msec {
		yours += fmt.Sprintf(", %s period", ms(l.Period))
	}
	if l.Burst > 0 {
		yours += fmt.Sprintf(", %s burst", ms(l.Burst))
	}
	p99 := row("this limit: "+yours, s, l)
	free := row("no limit", s, Limit{})
	if l.Burst < l.Quota {
		row(fmt.Sprintf("%s, %s burst", name, ms(l.Quota)), s, Limit{l.Quota, l.Period, l.Quota})
	}
	if short := l.Quota * 10 * msec / l.Period; l.Period > 10*msec && short >= msec {
		row(name+", 10 ms period", s, Limit{short, 10 * msec, 0})
	}
	if half := s.Threads / 2; half > 0 {
		row(fmt.Sprintf("%s, %s", yours, count(half, "thread")), Shape{half, min(s.Split, half), s.CPUs}, l)
	}

	if star {
		fmt.Fprintln(w, "\n* over this trace, work arrives faster than it can run: the times hold for this trace only,\n  and if it went on like this, the queue would keep growing")
	}

	code := 0
	if p99 == math.MaxInt64 || o.tooSmall(reqs, s, l) {
		code = 1
	}
	if o.target > 0 {
		target := int64(o.target * 1000)
		if p99 > target/margin {
			code = 1
		}
		fmt.Fprintf(w, "\nsmallest limit for a p99 of %g ms (%s period)\n", o.target, ms(l.Period))
		fmt.Fprintf(w, "%-34s %9s %9s\n", "", "at least", fmt.Sprintf("%dx margin", margin))
		for _, burst := range []bool{false, true} {
			name := map[bool]string{false: "without burst", true: "with a burst as big as the quota"}[burst]
			fmt.Fprintf(w, "%-34s %9s %9s\n", name, o.smallest(reqs, target, burst), o.smallest(reqs, target/margin, burst))
		}
		text := func(p99 int64) string {
			if p99 == math.MaxInt64 {
				return "none"
			}
			return ms(p99)
		}
		fmt.Fprintf(w, "with the margin, a predicted p99 has to be %s or less.\nIt is %s with this limit, %s with no limit\n",
			ms(target/margin), text(p99), text(free))
	}
	fmt.Fprint(w, caution)
	if min(s.Threads, s.CPUs) > 2 {
		fmt.Fprintln(w, "\nnote: the model was compared with a real kernel on 2 processors only; use `check` on your machine")
	}
	return code, nil
}

// smallest finds the lowest limit that meets the target, in steps of 0.1 CPU.
// shortcut: halving assumes that a larger limit is never slower; scan every step if that proves wrong.
func (o options) smallest(reqs []Request, target int64, burst bool) string {
	most := min(o.shape.Threads, o.shape.CPUs) * 10 // never throttles
	tenths := 1 + sort.Search(most, func(i int) bool {
		l := Limit{Quota: int64(i+1) * o.periodMS * msec / 10, Period: o.periodMS * msec}
		if burst {
			l.Burst = l.Quota
		}
		if l.Quota < msec || o.overloaded(o.shape, l) || o.tooSmall(reqs, o.shape, l) {
			return false
		}
		out := Simulate(reqs, o.shape, l)
		return out.Unfinished == 0 && quantile(out.Latency, 0.99) <= target
	})
	if tenths > most {
		return "none" // even without throttling it is slower
	}
	return fmt.Sprintf("%.1f CPU", float64(tenths)/10)
}

func check(o options, reqs []Request, w io.Writer) (int, error) {
	l, err := readLimit(o.cgroup)
	if err != nil {
		return 2, err
	}
	if l.Quota == 0 {
		return 2, fmt.Errorf("%s has no CPU limit, so there is nothing to check", o.cgroup)
	}
	before, err := readCounters(o.cgroup)
	if err != nil {
		return 2, err
	}
	start := time.Now()
	time.Sleep(o.length)
	after, err := readCounters(o.cgroup)
	if err != nil {
		return 2, err
	}
	real, seconds := after.since(before), time.Since(start).Seconds()
	if real.Usage <= 0 {
		return 2, errors.New("the service used no CPU in this time")
	}
	if o.cpuMS == 0 {
		o.cpuMS = float64(real.Usage) / 1000 / (o.rps * seconds)
		fmt.Fprintf(w, "measured: %.1f ms of CPU per request at %g requests/s\n", o.cpuMS, o.rps)
	}
	if o.overloaded(o.shape, l) {
		return 2, errors.New("the described work needs more CPU than the limit allows: check --rps and --cpu-ms")
	}
	if reqs, err = o.requests(10 * time.Minute); err != nil {
		return 2, err
	}
	model := Simulate(reqs, o.shape, l)
	header(w, l)
	fmt.Fprintf(w, "%-20s %8.2f %8.2f\n", "CPUs used", float64(real.Usage)/1e6/seconds, o.rps*o.cpuMS/1000)
	code := verdict(w, real, model)
	if code != 0 {
		fmt.Fprintln(w, "first try a longer --for, and the real number of requests per second in that time as --rps")
	}
	fmt.Fprintln(w, "response times: not judged, the kernel does not count them")
	return code, nil
}

func runBurn(o options, reqs []Request, w io.Writer) (int, error) {
	l, err := readLimit(o.cgroup)
	if err != nil {
		return 2, err
	}
	if o.overloaded(o.shape, l) {
		return 2, errors.New("the described work needs more CPU than there is: the queue would only grow")
	}
	before, err := readCounters(o.cgroup)
	if err != nil {
		return 2, err
	}
	latency, err := burn(reqs, o.shape)
	if err != nil {
		return 2, err
	}
	after, err := readCounters(o.cgroup)
	if err != nil {
		return 2, err
	}
	model := Simulate(reqs, o.shape, l)
	fmt.Fprintf(w, "%s\n", count(len(reqs), "request"))
	header(w, l)
	for _, q := range []float64{0.5, 0.9, 0.99} {
		fmt.Fprintf(w, "%-20s %8s %8s\n", fmt.Sprintf("p%g", q*100), ms(quantile(latency, q)), ms(quantile(model.Latency, q)))
	}
	realP99, modelP99 := quantile(latency, 0.99), quantile(model.Latency, 0.99)
	if l.Quota == 0 {
		fmt.Fprintln(w)
		return latencyVerdict(w, realP99, modelP99), nil
	}
	real := after.since(before)
	fmt.Fprintf(w, "%-20s %8s %8s\n", "throttled CPU time", ms(real.ThrottledTime), ms(model.ThrottledTime))
	return max(verdict(w, real, model), latencyVerdict(w, realP99, modelP99)), nil
}

func header(w io.Writer, l Limit) {
	if l.Quota == 0 {
		fmt.Fprint(w, "no limit")
	} else {
		fmt.Fprintf(w, "limit %g CPU: %s every %s, burst %s", l.cpus(), ms(l.Quota), ms(l.Period), ms(l.Burst))
	}
	fmt.Fprintf(w, "\n\n%-20s %8s %8s\n", "", "real", "model")
}

const (
	tolerance    = 10  // percentage points of throttled periods
	p99Tolerance = 0.2 // of the real p99
)

// verdict compares the share of throttled periods, and nothing else.
func verdict(w io.Writer, real Counters, model Outcome) int {
	a, b := share(real.Throttled, real.Periods), share(model.Throttled, model.Periods)
	fmt.Fprintf(w, "%-20s %7.0f%% %7.0f%%\n\n", "throttled periods", a, b)
	switch {
	case real.Periods < 50:
		fmt.Fprintf(w, "throttling: undecided, only %s of real activity, run it longer\n", count(int(real.Periods), "period"))
	case math.Abs(a-b) <= tolerance:
		fmt.Fprintf(w, "throttling: close, within %d points\n", tolerance)
		return 0
	default:
		fmt.Fprintf(w, "throttling: not close, more than %d points apart. Do not trust predictions from this description\n", tolerance)
	}
	return 1
}

func latencyVerdict(w io.Writer, real, model int64) int {
	word, code := "close", 0
	if math.Abs(float64(real-model)) > p99Tolerance*float64(real) {
		word, code = "not close", 1
	}
	fmt.Fprintf(w, "p99: %s, the real one is %.1f times the predicted one\n", word, float64(real)/float64(max(model, 1)))
	return code
}

func share(part, whole int64) float64 {
	return 100 * float64(part) / float64(max(whole, 1))
}

func ms(us int64) string {
	return strings.TrimSuffix(fmt.Sprintf("%.*f", map[bool]int{true: 1}[us < 10*msec], float64(us)/1000), ".0") + " ms"
}

func count(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}
