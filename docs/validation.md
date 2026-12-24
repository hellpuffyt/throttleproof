# Comparison with a real kernel

`burn` ran described work for real in a limited container, and the model got the same requests with the same
arrival times. All runs of three sets are below. None was left out because of its result.

**Machine:** Linux 6.8.0-117 on arm64, a virtual machine with 2 processors on a laptop, cgroup v2, 24 December 2026.
Other containers and programs were running the whole time.

| Set | Load of the 10-core laptop | Limited runs | Median error of p50 / p90 / p99 | Largest error of p99 | Throttled periods within 10 points |
|---|---|---|---|---|---|
| A | not logged; 5 shortly before | 10 | 16% / 9% / 14% | 36% | 10 of 10 |
| B | up to 35 | 10 | 28% / 24% / 22% | 82% | 9 of 10 |
| C | 11 to 42 | 10 | 40% / 34% / 52% | 95% | 6 of 10 |

What this shows:

- The target, set before any of these runs, was a median p99 error of at most 20%, and throttled periods within 10
  points in at least 75% of runs. **The two sets that ran after the model was final miss the p99 part** (22% and
  52%), and set C misses both. Set A meets it, but it is not a blind test: the model changed after it was measured.
- **Predictions are usually too low.** p99 was too low in 27 of 30 limited runs. The runs without any limit show why:
  their real p99 was also well above the model's, by a median factor of 2.9, because they waited for other
  programs.
- **Do not trust it on an overloaded machine.** There, waiting for a processor is worse than the limit. In set C,
  `burn` itself said "not close" in 4 of 10 runs.
- One line of arithmetic (whole periods to wait, plus the rest of the work) has median errors of 16% / 49% / 62% in
  set A. It is as good as the model for p50 and much worse for p90 and p99, because it knows no queue.
- Throttled CPU time is the weakest prediction, up to 3.3 times too high. `predict` does not print it.
- A shorter period made 60 ms requests slower at the median, as predicted: 95 to 128 ms in set A.

Limits of this evidence: one kernel, one small machine, artificial work with equal requests, and only 30 to 514
requests in a run. With so few, p99 is close to the slowest request. Bursts were tested, more than 2 busy processors
were not. A third attempt that would only count runs on a calm machine found no calm moment in 2.5 hours.

The order of events, because it matters: the model was written first, then set A was measured. Later the model was
simplified to agree with hand-calculated cases, and its numbers for set A were calculated again. It has no number
that was fitted to any set. Sets B and C ran after that. In set C the container also had priority over other
containers, as `scripts/validate.sh` does now.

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

## Repeat it

```sh
scripts/validate.sh all
```

This needs Docker with cgroup v2 and takes about 15 minutes. Exit code 1 means that at least one run was not close.
