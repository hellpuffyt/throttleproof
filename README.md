# throttleproof

A container uses 31% of its CPU limit on average, yet one request in a hundred takes four times as long.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/predict-dark.png">
  <img src="docs/images/predict-light.png" width="669" alt="throttleproof predict for 120 ms of CPU per request, 1.5 requests per second, 2 threads and a limit of 0.6 CPU. Average use is 31% of the limit. With this limit p99 is 478 ms and 44% of periods are throttled. With no limit p99 is 116 ms. A 60 ms burst gives 378 ms, a 10 ms period 673 ms, one thread 508 ms. The smallest limit for a p99 of 200 ms is 1.2 CPU, or 0.9 CPU with a burst.">
</picture>

throttleproof predicts the added delay for a CPU limit, burst and thread count you have not tried yet, and
[publishes its error](docs/validation.md) against real kernel counters. It works for limits of Docker, Kubernetes and
systemd, which all use the same Linux quota.

The cause is that Linux gives out the limit in periods of 100 ms. A few busy threads use their share in the first
milliseconds, and then all wait for the next period.

## Install

You need [Go](https://go.dev/dl/) 1.25 or later. There are no other dependencies. There is no released version yet.

```sh
git clone https://github.com/hellpuffyt/throttleproof.git
cd throttleproof
go build
```

## 60-second example

Describe the work, and give the limit you have or plan. This works on any system, not only Linux:

```sh
./throttleproof predict --cpu-ms 120 --rps 1.5 --threads 2 --split 2 --limit 0.6 --target-p99 200
```

That is 120 ms of CPU time for each request, 1.5 requests per second, and two threads that share each request. The
answer is the picture above. For this work:

- the limit costs 362 ms at p99;
- a shorter period, a common tip, makes these long requests slower;
- 1.2 CPU would meet the target, or 0.9 CPU with a burst. "No limit" would too, if you may remove it.

| Option | Meaning |
|---|---|
| `--cpu-ms`, `--rps` | CPU time of one request, and requests per second |
| `--trace FILE` | Your own requests instead: one `arrival_ms,cpu_ms` per line |
| `--threads`, `--split` | Worker threads, and how many of them share one request |
| `--limit`, `--period-ms`, `--burst-ms` | The limit in CPUs (0.6 is Kubernetes' `600m`), its period and burst |
| `--target-p99 MS` | Also find the smallest limit that meets this. Exit code 1 if yours does not. |
| `--cpus` | Processors of the machine, if there are fewer than threads |

`throttleproof predict --help` lists the rest.

## Is it true for my service?

Ask the kernel. Build for Linux with `CGO_ENABLED=0 GOOS=linux go build` (add `GOARCH=amd64` or `arm64` if the machine
differs from yours), copy the file into the limited container, and run it there while the service has its normal load:

```sh
./throttleproof check --rps 4 --threads 2 --for 60s
```

It measures the CPU time per request, predicts the share of throttled periods, and compares that with the kernel's
own count. The exit code is 0 if they are within 10 points. If they are not, the description does not fit and you
should not trust `predict` with it.

`burn` goes further: it runs the described work for real and compares response times. This script does it in a
limited Docker container:

```sh
scripts/validate.sh 40 100 0 --cpu-ms 120 --rps 1.5 --threads 2 --split 2
```

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/kernel-dark.png">
  <img src="docs/images/kernel-light.png" width="784" alt="scripts/validate.sh with a limit of 40 ms every 100 ms, 47 requests. Real against model: p50 298 and 207 ms, p90 529 and 423 ms, p99 704 and 527 ms, throttled CPU time 10365 and 14415 ms, throttled periods 62% and 61%. Verdict: close, within 10 points.">
</picture>

## How it works

It is a small simulator of the kernel's quota rules: a pool that is filled every period, slices of 5 ms for each
processor, unused time that is handed back, and burst. It plays the same random requests against every setting, so
rows can be compared. There are no fitted numbers. [docs/model.md](docs/model.md) has the rules and all
simplifications.

## How far off is it?

Thirty runs with a limit were measured against a real kernel, in three sets on one laptop. All of them are in
[docs/validation.md](docs/validation.md):

| Set | Median error of p99 | Throttled periods within 10 points |
|---|---|---|
| A, before the last changes to the model | 14% | 10 of 10 runs |
| B, final model, busy laptop | 22% | 9 of 10 runs |
| C, final model, overloaded laptop | 52% | 6 of 10 runs |

Predictions are usually too low: p99 was in 27 of the 30 runs, and real requests were slower than the model even
without a limit. Use them to compare settings, not as a promise.

## What it does not do

- **It does not know what else runs on the machine.** Real requests also wait for other containers, so real times
  are usually longer than predicted.
- **It counts CPU time only.** Waiting for a database or network is not included.
- **It was compared with one kernel and one machine:** Linux 6.8 on arm64 with 2 processors. For more than 2 busy
  processors the output says that this is unproven.
- **It is only as good as your description.** If requests differ a lot, use `--trace`.
- **It changes nothing.** Kubernetes has no pod setting for burst
  ([issue 104516](https://github.com/kubernetes/kubernetes/issues/104516)), and the period is a setting of the whole node.

Do you need it? If you may remove the CPU limit, that is often the simplest fix
([the case for it](https://github.com/inevolin/k8s-cpu-limits-analyzed)). throttleproof is for limits that have to
stay: shared clusters, paid plans, company rules.

## Comparison with neighbours

Checked on 24 December 2026.

| Tool | What it does | Difference |
|---|---|---|
| [cfsarmor](https://github.com/OGAbhinavMaurya/cfsarmor) | Finds throttled containers, estimates the penalty from counters, sets a shorter period or a burst | Looks at the limit you have now, not at others |
| [quota-lens](https://github.com/anshikapundeel/quota-lens) | Records counters and request times, explains the cause, compares before and after | Best for a diagnosis. You have to try a setting to see its effect |
| [CLOKS](https://github.com/tum-lkn/CLOKS) | Research simulator of whole Kubernetes clusters. It also predicts request times under CPU limits, from random or recorded arrivals, and its paper tests that | The closest one, and the better choice for autoscaling and load balancing. It has no burst, needs a cluster description, and does not compare itself with `cpu.stat` of your service |
| [cfsthrottle](https://github.com/v-code01/cfsthrottle) | A measured experiment: limit against latency on a real cluster | Results for one workload, not a tool for yours |

## Tests

```sh
go test ./...
scripts/faults.sh
```

The model has to give answers that were worked out by hand from the kernel's rules. `scripts/faults.sh` puts 16
deliberate faults into a copy, one at a time, and the tests have to notice each one. `scripts/validate.sh all`
repeats the comparison with a real kernel in about 15 minutes.

## Licence

[MIT](LICENSE)
