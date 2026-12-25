# throttleproof

A container can use 31% of its CPU limit on average and still make its slowest requests wait several times as long.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/predict-dark.png">
  <img src="docs/images/predict-light.png" width="822" alt="throttleproof predict for 120 ms of CPU per request, 1.5 requests per second, 2 threads and a limit of 0.6 CPU. Average use is 31% of the limit. Predicted p99: 478 ms with this limit and 44% of periods throttled, 116 ms with no limit, 378 ms with a 60 ms burst, 673 ms with a 10 ms period, 508 ms with one thread. The smallest limit for a p99 of 300 ms is at least 0.9 CPU, or 1.4 CPU with a 2x margin, which wants a predicted p99 of 150 ms or less. A note says that in 37 of 41 real runs of 11 settings p99 was higher than predicted.">
</picture>

throttleproof predicts the added delay for a CPU limit, burst and thread count you have not tried yet, and
publishes its error against real kernel counters. Use it to
put settings in order and to see the share of throttled periods, on a machine that is not overloaded. **It is no
promise that a p99 target is met:** in 37 of 41 real runs p99 was higher than predicted
([details](#how-far-off-is-it)). It works for limits of Docker, Kubernetes and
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
./throttleproof predict --cpu-ms 120 --rps 1.5 --threads 2 --split 2 --limit 0.6 --target-p99 300
```

That is 120 ms of CPU time for each request, 1.5 requests per second, and two threads that share each request. The
answer is the picture above. For this work the model predicts that:

- the limit adds about 360 ms at p99;
- a shorter period, a common tip, makes these long requests slower. For this work that was not measured. For other work
  the median got slower in all four sets, but p99 went both ways;
- the target needs **at least** 0.9 CPU. That is a lower bound, because real p99 is usually higher than predicted.

The second column aims at half your target. This margin helps, but it is no promise either. The same work in real runs,
on two processors:

| Limit | Predicted p99 | Real p99 | Load of the 10-core laptop |
|---|---|---|---|
| 1.4 CPU, the advice with the margin | 128 ms | **342 ms, over the target of 300** | about 13, a reviewer's run without priority |
| 1.2 CPU | 138 ms | 199 ms | about 4, with priority over other containers |
| 1.2 CPU | 138 ms | 285 and 264 ms | 34 to 43, a reviewer's runs without priority |

| Option | Meaning |
|---|---|
| `--cpu-ms`, `--rps` | CPU time of one request, and requests per second |
| `--trace FILE` | Your own requests instead, and results for just these requests: one `arrival_ms,cpu_ms` per line, with or without that header |
| `--threads`, `--split` | Worker threads, and how many of them share one request |
| `--limit`, `--period-ms`, `--burst-ms` | The limit in CPUs (0.6 is Kubernetes' `600m`), its period and burst |
| `--target-p99 MS` | Also find the smallest limit whose predicted p99 meets this, and the same with a 2x margin. Exit code 1 if yours does not meet it with the margin. |
| `--cpus` | Processors of the machine, if there are fewer than threads |

`throttleproof predict --help` lists the rest.

## Is it true for my service?

Ask the kernel. Build for Linux with `CGO_ENABLED=0 GOOS=linux go build` (add `GOARCH=amd64` or `arm64` if the machine
differs from yours), copy the file into the limited container, and run it there while the service has its normal load:

```sh
./throttleproof check --rps 4 --threads 2 --for 5m
```

It measures the CPU time per request, predicts the share of throttled periods, and compares that with the kernel's
own count. The exit code is 0 if they are within 10 points. If they are not, the description does not fit and you
should not trust `predict` with it. Give it several minutes, and as `--rps` the number of requests that really arrived
in that time, not a planned one: the CPU time per request is calculated from it. With 38 seconds and a nominal rate it
once said "not close" about a correct description. **It does not judge response times:** the kernel does not count them.

`burn` goes further: it runs the described work for real and also judges p99, which has to be within 20%. **Do not run it
in a container that serves users,** because it spends the same CPU quota. This script does it in a limited Docker
container of its own:

```sh
scripts/validate.sh 40 100 0 --cpu-ms 120 --rps 1.5 --threads 2 --split 2
```

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/kernel-dark.png">
  <img src="docs/images/kernel-light.png" width="784" alt="scripts/validate.sh with a limit of 40 ms every 100 ms, 47 requests. Real against model: p50 258 and 207 ms, p90 499 and 423 ms, p99 597 and 527 ms, throttled CPU time 14916 and 14415 ms, throttled periods 65% and 61%. Throttling is close, within 10 points. p99 is close, the real one is 1.1 times the predicted one.">
</picture>

## How it works

It is a small simulator of the kernel's quota rules: a pool that is filled every period, slices of 5 ms for each
processor, unused time that is handed back, and burst. It plays the same random requests against every setting, so
rows can be compared. There are no fitted numbers. [docs/model.md](docs/model.md) has the rules and all
simplifications.

## How far off is it?

Forty-one runs with a limit were measured against a real kernel, in four sets on one laptop. They cover 11 different
settings, most of them repeated in every set. The last two columns count pairs of settings for the same work, and say
how often the model and one line of arithmetic put the slower p99 first.

| Set | Median error of p99 | Throttled periods within 10 points | p99 within the 2x margin | Right order: model | Right order: arithmetic |
|---|---|---|---|---|---|
| A, before the last changes to the model | 14% | 10 of 10 runs | 10 of 10 runs | 17 of 18 | 12 of 18 |
| B, final model, busy laptop | 22% | 9 of 10 runs | 8 of 10 runs | 13 of 18 | 9 of 18 |
| C, final model, overloaded laptop, with priority | 52% | 6 of 10 runs | 5 of 10 runs | 13 of 18 | 11 of 18 |
| D, final model, moderate load, with priority | 14% | 11 of 11 runs | 10 of 11 runs | 21 of 22 | 16 of 22 |

**In sets C and D the test container had priority over all other containers. A normal service does not have that,** so
its error can be larger: set B, without it, had 22%. Set D repeats the settings of set B with the same model and adds
one. It is not a test on new work. In 5 of its 11 runs p99 was still more than 20% off.

So use it to compare settings, not as a promise, and not on an overloaded machine: in set C it ordered only 4 of 8
pairs of limits correctly. [docs/validation.md](docs/validation.md) has every run, and the target that sets B and C
missed.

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

The model has to give answers that were worked out by hand from the kernel's rules. `scripts/faults.sh` puts 26
deliberate faults into a copy, one at a time, and the tests have to notice each one. `scripts/validate.sh all`
repeats the comparison with a real kernel in about 16 minutes. It gives its containers priority over your others while it
runs. For runs with a burst it uses `--privileged`, which gives the image full access to the Docker host
([SECURITY.md](SECURITY.md)).

## Licence

[MIT](LICENSE)
