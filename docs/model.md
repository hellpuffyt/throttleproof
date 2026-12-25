# The model

Linux gives a limited group a **quota** of CPU time for each **period**, normally 100 ms. A limit of 0.4 CPU is
40 ms per period. Two busy threads use that up in 20 ms, and then both wait 80 ms for the next period. Average use
does not show this. The rules are in the kernel's
[documentation](https://docs.kernel.org/scheduler/sched-bwc.html); details were read in
[kernel/sched/fair.c of Linux 6.8](https://github.com/torvalds/linux/blob/v6.8/kernel/sched/fair.c). No kernel code
is copied.

throttleproof steps through time, 0.1 ms at a time:

1. Requests arrive at random (a Poisson process) or from your trace. A request is split into `--split` equal parts.
   Parts wait in one queue for `--threads` workers.
2. A processor takes quota from the group's pool in slices of 5 ms. When its slice is used up and the pool is
   empty, it is throttled.
3. A processor with nothing to do hands its slice back, except 1 ms. If more than one slice is in the pool,
   throttled processors go on.
4. Each period adds the quota to the pool, up to quota plus burst. Anything above that is lost.
5. As in the kernel, a period counts as throttled when a processor is still throttled at its end, and periods stop
   counting when the group is idle.
6. Threads that share a processor take turns of 3 ms.

There are no fitted numbers.

A trace ends, so its times are always finite, also when work arrives faster than it can run. `predict` marks such rows
with `*`. If both halves of the trace overload the limit but not the machine, the limit does not pass and is not
recommended.

## What is left out

- **Other work on the machine.** The model assumes that a processor is free for every thread, up to `--cpus`. Real
  requests also wait for other containers. This makes predictions too low, with or without a limit.
- **Waiting for a database, disk or network.** Add that time to the result yourself. A worker that waits holds its
  place in the queue, and the model does not know that.
- **Overrun.** The kernel notices an empty slice at a timer tick, some milliseconds late, and takes the time back later.
- **Limits of parent groups.** A Kubernetes pod can have its own limit above the container's.
- **Requests that start in step with the periods.** Random arrivals have no fixed relation to them. For a job that
  runs every 100 ms, results depend on where in the period it starts.
- **Chance.** The slowest 1% depends on the random arrivals. Repeat with another `--seed` to see how much. When a
  request ends close to the edge of a period, a small difference costs or saves a whole period.
- **Limits close to average use.** The queue then depends on rare crowds, so p99 grows with the length of the run.
- `--target-p99` finds the smallest limit by halving, in steps of 0.1 CPU. It assumes that a larger limit is never
  slower.

## Describing your program

- `--threads` is how many requests, or parts of requests, can use the CPU at the same time: the size of the worker
  pool, or `GOMAXPROCS` for a busy Go program.
- `--split` is more than 1 when one request uses several threads at once: parallel garbage collection, a parallel
  query, a numeric library.
- `--cpu-ms` is CPU time, not response time. `check` measures it if you leave it out: CPU time used, divided by
  `--rps` times seconds. So give the rate that really arrived, and measure for minutes.
- Requests that differ a lot need `--trace`: one line per request with arrival time and CPU time in milliseconds.
  With only an average, p99 is too low.
