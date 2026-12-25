# Engineering journal

## 24 December 2026: first version

**Riskiest assumption:** a small model of the quota rules can predict what the kernel does for a setting that was not
tried. A first version was compared with a real container before anything else was built. One line of arithmetic was
the rival to beat. It was as good for p50 and much worse for p90 and p99. See [validation.md](validation.md).

**What went wrong on the way**

- A shortcut that skips idle time also skipped requests that were still in the queue. With no limit, p50 was 20
  seconds instead of 60 ms. It is now one of the deliberate faults.
- The first version gave a processor its slice after it had run, not before. Hand-calculated cases showed it.
- Two deliberate faults were missed at first: nobody woke a throttled processor, and idle periods were counted. Both
  got a new hand-calculated test.
- Other containers disturbed the measurements. A rule to count only quiet runs was given up, because no run ever
  passed it. All runs of three sets are published instead, and the others are listed.

**Output on macOS, arm64, Go 1.27.3**

```text
$ go test -count=1 -cover ./...
ok  	github.com/hellpuffyt/throttleproof	1.660s	coverage: 82.4% of statements
$ go test -count=1 -race ./...
ok  	github.com/hellpuffyt/throttleproof	4.838s
$ scripts/faults.sh
caught  the pool is never filled again
caught  unused quota is saved without a cap
caught  burst is ignored
caught  a CPU keeps its unused slice
caught  returned time is invented
caught  returned time wakes nobody
caught  throttled periods are counted as normal
caught  idle periods are counted
caught  the queue is skipped when workers go idle together
caught  threads that share a CPU never take turns
caught  latency ignores the time in the queue
caught  a request is done after its first part
caught  overload is not noticed
caught  the target is ignored
caught  every comparison is close
caught  a short check is trusted
```

**Output on Linux 6.8, arm64, before the review below:** the test program was built on macOS and run in a container.

```text
--- PASS: TestPredict (0.04s)
--- PASS: TestOverloadIsSaid (0.16s)
--- PASS: TestBadInputIsRefused (0.00s)
--- PASS: TestCgroupFiles (0.00s)
--- PASS: TestCheckNeedsALimitAndRealActivity (1.00s)
--- PASS: TestVerdict (0.00s)
--- PASS: TestHandCalculated (0.00s)
--- PASS: TestIdleCPUHandsBackItsSlice (0.00s)
--- PASS: TestReturnedTimeWakesAThrottledCPU (0.00s)
--- PASS: TestNoWorkIsLostAndNoQuotaIsInvented (1.39s)
--- PASS: TestQuantileIsAValueThatOccurred (0.00s)
PASS
```

**Not tested:** Linux on amd64 (it compiles), Go 1.25, more than 2 busy processors, other kernels, Kubernetes, the
default image of `scripts/validate.sh` (the runs used `IMAGE=python:3.13-alpine`), and the CI workflow on GitHub.

## 24 December 2026: after an independent review

The reviewer wrote a second simulator from the kernel's rules. It agreed within 1 ms in 12 settings. The numbers were
right, but what was said about them was not good enough. Changed:

- `--target-p99` gave limits that were too small, without a warning. It now says "at least" and adds a 2x margin.
- Every `predict` table now states the measured error.
- `burn` said "close" while p99 was up to 7.4 times off. It now judges p99 too, and `check` says that it cannot.
- A trace that needs more CPU than the limit got normal numbers and a recommendation. A failing test came first.
- A trace header as in the README was refused, a huge `--burst-ms` overflowed, and `--for 0s` meant the default. Failing
  tests came first.
- `scripts/validate.sh` asks for a private cgroup namespace. It also makes the container read-only.
- [validation.md](validation.md) now has the ranking of settings, the missed target in full and the runs that were
  left out.

The model was not changed.

**Output on macOS, arm64, Go 1.27.3**

```text
$ go test -count=1 -cover ./...
ok  	github.com/hellpuffyt/throttleproof	2.240s	coverage: 85.7% of statements
$ go test -count=1 -race ./...
ok  	github.com/hellpuffyt/throttleproof	4.131s
$ scripts/faults.sh
caught  the pool is never filled again
caught  unused quota is saved without a cap
caught  burst is ignored
caught  a CPU keeps its unused slice
caught  returned time is invented
caught  returned time wakes nobody
caught  throttled periods are counted as normal
caught  idle periods are counted
caught  the queue is skipped when workers go idle together
caught  threads that share a CPU never take turns
caught  latency ignores the time in the queue
caught  a request is done after its first part
caught  overload is not noticed
caught  the target is ignored
caught  every comparison is close
caught  a short check is trusted
caught  an overloaded trace gets normal numbers
caught  the margin is not applied
caught  a wrong p99 is called close
caught  check does not say what it leaves out
caught  the measured error is not shown
```

## 25 December 2026: a blind set

Set D ran with the unchanged model and the new `scripts/validate.sh`, without and with a burst. Its rule was written
first. It met the original target that sets B and C had missed. The laptop slept during 12 runs; these were repeated and
are listed.

**Output on Linux 6.8, arm64**

```text
--- PASS: TestPredict (0.00s)
--- PASS: TestOverloadIsSaid (0.01s)
--- PASS: TestOverloadedTraceIsSaid (0.01s)
--- PASS: TestTraceHeaders (0.00s)
--- PASS: TestBadInputIsRefused (0.00s)
--- PASS: TestCgroupFiles (0.00s)
--- PASS: TestCheckNeedsALimitAndRealActivity (1.00s)
--- PASS: TestVerdict (0.00s)
--- PASS: TestLatencyVerdict (0.00s)
--- PASS: TestCheckSaysWhatItDoesNotJudge (1.03s)
--- PASS: TestHandCalculated (0.00s)
--- PASS: TestIdleCPUHandsBackItsSlice (0.00s)
--- PASS: TestReturnedTimeWakesAThrottledCPU (0.00s)
--- PASS: TestNoWorkIsLostAndNoQuotaIsInvented (0.23s)
--- PASS: TestQuantileIsAValueThatOccurred (0.00s)
PASS
```
