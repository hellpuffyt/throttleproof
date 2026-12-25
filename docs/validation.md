# Comparison with a real kernel

`burn` ran described work for real in a limited container, and the model got the same requests with the same
arrival times. All runs of four sets are below. None of them was left out because of its
result. Other runs are listed too.

**Machine:** Linux 6.8.0-117 on arm64, a virtual machine with 2 processors on a laptop, cgroup v2, 24 and 25 December 2026.
Other containers and programs were running the whole time.

| Set | Load of the 10-core laptop | Limited runs | Median error of p50 / p90 / p99 | Largest error of p99 | Throttled periods within 10 points |
|---|---|---|---|---|---|
| A | not logged; 5 shortly before | 10 | 16% / 9% / 14% | 36% | 10 of 10 |
| B | up to 35 | 10 | 28% / 24% / 22% | 82% | 9 of 10 |
| C | 11 to 42 | 10 | 40% / 34% / 52% | 95% | 6 of 10 |
| D | 4 to 12 at the start, 4 to 21 at the end | 11 | 23% / 19% / 14% | 54% | 11 of 11 |

What this shows:

- The target, set before any of these runs, had three parts: a median p99 error of at most 20%, throttled periods
  within 10 points in at least 75% of runs, and a smaller p99 error than one line of arithmetic. It ended with "else
  stop and report".
  - Set A met all three, but it is not a blind test: the model changed after it was measured.
  - **Sets B and C, on a busy and an overloaded machine, missed the first part** (22% and 52%), and set C also missed
    the second. The project went on instead of stopping, because the model still beat arithmetic and ordered settings
    better.
  - Set D was measured later, with the same final model. It repeats the settings of set B and adds one, so it is a
    repeat with a frozen model and not a test on new work. Its rule was written down before: start each run only when
    the load is below 12, publish every run, and repeat only those that the laptop slept through. **It met all three parts.**
    That depends on leaving out the 12 runs that the laptop slept through: with them added, the median p99 error is
    16%, and with first attempts instead of their repeats it is 23.5%, which misses the target.
- So the error depends on how busy the machine is. This is one laptop: `check` and `burn` tell you about yours.
- **Predictions are usually too low.** p99 was too low in 37 of 41 limited runs. The runs without any limit show why:
  their real p99 was also well above the model's, by a median factor of 2.8, because they waited for other
  programs.
- **Do not trust it on an overloaded machine.** There, waiting for a processor is worse than the limit. In set C,
  4 of 10 runs were more than 10 points away.
- One line of arithmetic (whole periods to wait, plus the rest of the work) is as good as the model for p50 and worse
  for p90 and p99. It is a weak rival there, because it knows no queue and no burst. A reviewer's plain queue without
  periods had p99 errors of about 62%, 45% and 42%: on the overloaded machine it was better than this model.
- A `burn` that was "close" in throttling could still be far off in p99: 1653 ms against 223 ms in the worst case. At
  the time it did not say so. Now it judges both.
- Throttled CPU time is the weakest prediction, up to 3.3 times too high. `predict` does not print it.
- A shorter period made 60 ms requests slower at the median in all sets, as predicted: 95 to 128 ms in set A. p99 went
  both ways: 342 to 401 ms in A, 1656 to 469 ms in B, 916 to 12434 ms in C, 338 to 434 ms in D.

Limits of this evidence: 41 limited runs, but only 11 different settings; sets C and D had priority over other
containers, which a normal service does not have; one kernel, one small machine, artificial work with equal requests, and only 30 to 514
requests in a run. With so few, p99 is close to the slowest request. Bursts were tested, more than 2 busy processors
were not. A third attempt that would only count runs on a calm machine found no calm moment in 2.5 hours.

The order of events, because it matters: the model was written first, then set A was measured. Later the model was
simplified to agree with hand-calculated cases, and its numbers for set A were calculated again. It has no number
that was fitted to any set. Sets B, C and D ran after that. In sets C and D the container also had priority over
other containers, as `scripts/validate.sh` gives it now.

## Median errors, model and arithmetic

| Set | p50 | p90 | p99 |
|---|---|---|---|
| A | 16% / 16% | 9% / 49% | 14% / 62% |
| B | 28% / 27% | 24% / 51% | 22% / 73% |
| C | 40% / 49% | 34% / 77% | 52% / 84% |
| D | 23% / 22% | 19% / 50% | 14% / 70% |

## Does it order settings correctly?

Pairs of settings for the same work, ordered by p99:

| Set | All pairs: model | All pairs: arithmetic | Pairs of limits only: model | Pairs of limits only: arithmetic |
|---|---|---|---|---|
| A | 17 of 18 | 12 of 18 | 8 of 8 | 5 of 8 |
| B | 13 of 18 | 9 of 18 | 6 of 8 | 4 of 8 |
| C | 13 of 18 | 11 of 18 | 4 of 8 | 3 of 8 |
| D | 21 of 22 | 16 of 22 | 11 of 11 | 8 of 11 |

On the overloaded machine, the order of two limits was no better than a coin.

## Where the 2x margin comes from

`--target-p99` also shows the limit that meets half the target. The real p99 was at most this many times the prediction:

| Factor | A | B | C | D | Together |
|---|---|---|---|---|---|
| 1.25 | 10 of 10 | 4 of 10 | 2 of 10 | 7 of 11 | 23 of 41 |
| 1.5 | 10 of 10 | 7 of 10 | 3 of 10 | 10 of 11 | 30 of 41 |
| 2 | 10 of 10 | 8 of 10 | 5 of 10 | 10 of 11 | 33 of 41 |
| 3 | 10 of 10 | 8 of 10 | 6 of 10 | 11 of 11 | 35 of 41 |

The factor 2 was chosen after sets A to C and before set D. On the overloaded machine it covered half of the runs, and
a reviewer's run missed it with 2.7 times (below). After 2, a larger margin gains little. It is not a
forecast for your machine. The model itself has no margin.

## Runs that are not in the tables
Raw output was kept only for the 12 runs of set D at the end of this list. The other numbers cannot be checked.

- Three development runs of 15 to 20 seconds with the first version. Real / model p99: 118 / 104, 275 / 254 and
  266 / 220 ms. Two short ones without a limit: 104 / 31 and 190 / 167 ms.
- Trials of the script and of container priority, of 4 to 20 seconds. Without a limit, 60 ms requests had a real p99 of
  151 ms, and of 92 ms with priority. This is why the script now asks for priority.
- 12 runs without a limit that were to show a quiet machine. The rule was a p90 within 1.25 times the 60 ms of the
  model. All failed it: 291, 187, 114, 9484, 136, 136, 82, 117, 100, 87, 96 and 111 ms. The laptop was probably asleep
  during the fourth.
- An earlier picture for the README, a run with a burst from a fresh clone, and a 10 second trial before set D: 704 /
  527, 715 / 427 and 520 / 427 ms.
- The picture that the README shows now: 597 / 527 ms.
- 12 runs of set D during which the laptop slept. They took 151 to 4135 seconds instead of about 52, so they were
  repeated, as the rule says. Three were of 40 of 100 ms with two threads, model p99 193 ms: 596, 325 and 225 ms. Nine
  were of the same with one thread, model 180 ms: 199, 1586, 209, 214, 204, 411, 389, 197 and 258 ms.
- Five runs by a reviewer, without priority, of 120 ms requests on two threads. Real / model p99 on a very busy laptop
  (load 34 to 43): 285 / 138 and 264 / 138 ms at 1.2 CPU, 230 / 103 ms with no limit. At a load of about 13: 658 / 527
  ms at 0.4 CPU, and 342 / 128 ms at 1.4 CPU. That last limit was the advice with the 2x margin for a target of 300 ms.

## All runs

Times are real / model, in milliseconds. "Shared" means that two threads share each request.

### Set A: 30 seconds for each run

| Work | Limit | p50 | p90 | p99 | Throttled periods | Throttled CPU time |
|---|---|---|---|---|---|---|
| 120 ms, 1.5/s, 2 threads, shared | none | 88 / 60 | 161 / 60 | 210 / 102 |  |  |
| 120 ms, 1.5/s, 2 threads, shared | 40 of 100 ms | 238 / 206 | 445 / 422 | 552 / 527 | 62% / 61% | 13.6 / 14.4 s |
| 120 ms, 1.5/s, 2 threads, shared | 80 of 100 ms | 124 / 93 | 196 / 142 | 268 / 218 | 26% / 30% | 1.9 / 3.2 s |
| 120 ms, 1.5/s, 2 threads, shared | 40 of 100 ms, burst 40 | 161 / 109 | 388 / 322 | 510 / 427 | 46% / 43% | 7.1 / 7.2 s |
| 60 ms, 4/s, 2 threads | none | 67 / 60 | 100 / 60 | 352 / 60 |  |  |
| 60 ms, 4/s, 2 threads | 50 of 100 ms | 95 / 98 | 207 / 210 | 342 / 295 | 39% / 44% | 5.5 / 7.0 s |
| 60 ms, 4/s, 2 threads | 5 of 10 ms | 128 / 113 | 296 / 244 | 401 / 547 | 86% / 88% | 10.8 / 10.7 s |
| 200 ms, 1/s, 2 threads, shared | none | 135 / 100 | 147 / 100 | 239 / 173 |  |  |
| 200 ms, 1/s, 2 threads, shared | 50 of 100 ms | 346 / 320 | 655 / 579 | 911 / 786 | 62% / 68% | 10.0 / 13.1 s |
| 200 ms, 1/s, 2 threads, shared | 50 of 100 ms, burst 50 | 257 / 221 | 508 / 479 | 680 / 686 | 57% / 54% | 7.6 / 8.6 s |
| 200 ms, 1/s, 2 threads, shared | 100 of 100 ms | 180 / 147 | 254 / 204 | 334 / 322 | 28% / 36% | 1.5 / 3.1 s |
| 25 ms, 10/s, 2 threads | none | 27 / 25 | 39 / 25 | 71 / 27 |  |  |
| 25 ms, 10/s, 2 threads | 40 of 100 ms | 41 / 29 | 151 / 145 | 221 / 191 | 40% / 41% | 8.0 / 9.8 s |
| 25 ms, 10/s, 1 thread | 40 of 100 ms | 36 / 29 | 117 / 119 | 174 / 172 | 38% / 41% | 4.3 / 4.8 s |

### Set B: 50 seconds for each run

| Work | Limit | p50 | p90 | p99 | Throttled periods | Throttled CPU time |
|---|---|---|---|---|---|---|
| 120 ms, 1.5/s, 2 threads, shared | none | 96 / 60 | 182 / 60 | 378 / 103 |  |  |
| 120 ms, 1.5/s, 2 threads, shared | 40 of 100 ms | 237 / 200 | 472 / 418 | 929 / 740 | 62% / 60% | 21.3 / 22.9 s |
| 120 ms, 1.5/s, 2 threads, shared | 40 of 100 ms, burst 40 | 171 / 102 | 400 / 318 | 729 / 640 | 33% / 41% | 6.7 / 10.7 s |
| 120 ms, 1.5/s, 2 threads, shared | 80 of 100 ms | 122 / 89 | 206 / 132 | 279 / 223 | 27% / 29% | 3.0 / 4.9 s |
| 60 ms, 4/s, 2 threads | none | 66 / 60 | 94 / 60 | 165 / 60 |  |  |
| 60 ms, 4/s, 2 threads | 50 of 100 ms | 155 / 102 | 1114 / 221 | 1656 / 296 | 35% / 45% | 7.4 / 12.0 s |
| 60 ms, 4/s, 2 threads | 5 of 10 ms | 158 / 113 | 339 / 255 | 469 / 670 | 80% / 89% | 15.8 / 18.2 s |
| 200 ms, 1/s, 2 threads, shared | none | 157 / 100 | 268 / 100 | 785 / 174 |  |  |
| 200 ms, 1/s, 2 threads, shared | 50 of 100 ms | 348 / 321 | 640 / 562 | 885 / 786 | 64% / 66% | 17.9 / 22.2 s |
| 200 ms, 1/s, 2 threads, shared | 50 of 100 ms, burst 50 | 257 / 221 | 514 / 462 | 714 / 686 | 48% / 52% | 8.8 / 14.1 s |
| 200 ms, 1/s, 2 threads, shared | 100 of 100 ms | 188 / 148 | 296 / 204 | 427 / 322 | 28% / 35% | 1.9 / 5.0 s |
| 25 ms, 10/s, 2 threads | none | 36 / 25 | 100 / 25 | 242 / 33 |  |  |
| 25 ms, 10/s, 2 threads | 40 of 100 ms | 66 / 25 | 180 / 138 | 309 / 193 | 37% / 38% | 11.8 / 14.1 s |
| 25 ms, 10/s, 1 thread | 40 of 100 ms | 73 / 25 | 354 / 118 | 777 / 180 | 39% / 37% | 7.8 / 7.1 s |

### Set C: 50 seconds for each run, with priority

| Work | Limit | p50 | p90 | p99 | Throttled periods | Throttled CPU time |
|---|---|---|---|---|---|---|
| 120 ms, 1.5/s, 2 threads, shared | none | 65 / 60 | 99 / 60 | 158 / 103 |  |  |
| 120 ms, 1.5/s, 2 threads, shared | 40 of 100 ms | 250 / 200 | 462 / 418 | 849 / 740 | 64% / 60% | 24.3 / 22.9 s |
| 120 ms, 1.5/s, 2 threads, shared | 40 of 100 ms, burst 40 | 133 / 102 | 358 / 318 | 733 / 640 | 47% / 41% | 12.0 / 10.7 s |
| 120 ms, 1.5/s, 2 threads, shared | 80 of 100 ms | 151 / 89 | 768 / 132 | 1653 / 223 | 23% / 29% | 3.9 / 4.9 s |
| 60 ms, 4/s, 2 threads | none | 77 / 60 | 139 / 60 | 183 / 60 |  |  |
| 60 ms, 4/s, 2 threads | 50 of 100 ms | 274 / 102 | 683 / 221 | 916 / 296 | 34% / 45% | 7.3 / 12.0 s |
| 60 ms, 4/s, 2 threads | 5 of 10 ms | 4782 / 113 | 11709 / 255 | 12434 / 670 | 65% / 89% | 30.5 / 18.2 s |
| 200 ms, 1/s, 2 threads, shared | none | 224 / 100 | 383 / 100 | 488 / 174 |  |  |
| 200 ms, 1/s, 2 threads, shared | 50 of 100 ms | 459 / 321 | 720 / 562 | 1035 / 786 | 57% / 66% | 14.2 / 22.2 s |
| 200 ms, 1/s, 2 threads, shared | 50 of 100 ms, burst 50 | 350 / 221 | 685 / 462 | 1067 / 686 | 37% / 52% | 6.9 / 14.1 s |
| 200 ms, 1/s, 2 threads, shared | 100 of 100 ms | 245 / 148 | 492 / 204 | 789 / 322 | 16% / 35% | 1.5 / 5.0 s |
| 25 ms, 10/s, 2 threads | none | 48 / 25 | 176 / 25 | 407 / 33 |  |  |
| 25 ms, 10/s, 2 threads | 40 of 100 ms | 60 / 25 | 168 / 138 | 344 / 193 | 41% / 38% | 13.0 / 14.1 s |
| 25 ms, 10/s, 1 thread | 40 of 100 ms | 60 / 25 | 181 / 118 | 659 / 180 | 40% / 37% | 6.7 / 7.1 s |

### Set D: 50 seconds for each run, with priority, started at moderate load

| Work | Limit | p50 | p90 | p99 | Throttled periods | Throttled CPU time |
|---|---|---|---|---|---|---|
| 120 ms, 1.5/s, 2 threads, shared | none | 71 / 60 | 148 / 60 | 315 / 103 |  |  |
| 120 ms, 1.5/s, 2 threads, shared | 40 of 100 ms | 282 / 200 | 682 / 418 | 967 / 740 | 59% / 60% | 16.2 / 22.9 s |
| 120 ms, 1.5/s, 2 threads, shared | 40 of 100 ms, burst 40 | 170 / 102 | 419 / 318 | 743 / 640 | 47% / 41% | 11.2 / 10.7 s |
| 120 ms, 1.5/s, 2 threads, shared | 80 of 100 ms | 115 / 89 | 204 / 132 | 472 / 223 | 30% / 29% | 4.5 / 4.9 s |
| 60 ms, 4/s, 2 threads | none | 65 / 60 | 99 / 60 | 151 / 60 |  |  |
| 60 ms, 4/s, 2 threads | 50 of 100 ms | 105 / 102 | 244 / 221 | 338 / 296 | 42% / 45% | 7.9 / 12.0 s |
| 60 ms, 4/s, 2 threads | 5 of 10 ms | 148 / 113 | 313 / 255 | 434 / 670 | 85% / 89% | 14.8 / 18.2 s |
| 200 ms, 1/s, 2 threads, shared | none | 137 / 100 | 269 / 100 | 447 / 174 |  |  |
| 200 ms, 1/s, 2 threads, shared | 50 of 100 ms | 349 / 321 | 650 / 562 | 847 / 786 | 66% / 66% | 19.5 / 22.2 s |
| 200 ms, 1/s, 2 threads, shared | 50 of 100 ms, burst 50 | 259 / 221 | 541 / 462 | 720 / 686 | 53% / 52% | 10.9 / 14.1 s |
| 200 ms, 1/s, 2 threads, shared | 100 of 100 ms | 175 / 148 | 254 / 204 | 450 / 322 | 26% / 35% | 2.9 / 5.0 s |
| 25 ms, 10/s, 2 threads | none | 27 / 25 | 48 / 25 | 70 / 33 |  |  |
| 25 ms, 10/s, 2 threads | 40 of 100 ms | 41 / 25 | 150 / 138 | 209 / 193 | 38% / 38% | 13.2 / 14.1 s |
| 25 ms, 10/s, 1 thread | 40 of 100 ms | 36 / 25 | 133 / 118 | 195 / 180 | 36% / 37% | 7.3 / 7.1 s |
| 120 ms, 1.5/s, 2 threads, shared | 120 of 100 ms | 64 / 60 | 95 / 60 | 199 / 138 | 5% / 4% | 0.3 / 0.3 s |

## Repeat it

```sh
scripts/validate.sh all
```

This needs Docker with cgroup v2 and takes about 16 minutes. Exit code 1 means that at least one run was not
close, in throttled periods or in p99. Expect that on a busy machine.
