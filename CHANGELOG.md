# Changelog

## 0.1.0 (25 December 2026)

First version.

- `predict`: response times and throttled periods for a CPU limit, and for no limit, a burst, a shorter period
  and fewer threads. `--target-p99` finds the smallest limit, and the same with a 2x margin. `--trace` takes your own requests.
- `check`: compares the prediction with the kernel's counters of a running service.
- `burn`: runs the described work for real and judges p99 too.
