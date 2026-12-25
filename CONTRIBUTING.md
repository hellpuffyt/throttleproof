# Contributing

A useful report of a wrong prediction has the output of `throttleproof check` or `burn`, the kernel version and
what else ran on the machine.

```sh
gofmt -l .
go vet ./...
go test ./...
scripts/faults.sh
scripts/kernel-check-test.sh
```

- A change to `model.go` needs a case in `model_test.go` whose answer you worked out by hand from the
  [kernel's rules](https://docs.kernel.org/scheduler/sched-bwc.html), and a fault in `scripts/faults.sh`.
- It also needs new runs of `scripts/validate.sh all`. Publish the errors as they are, also when they got worse. Then
  update the numbers in the README and in `caution` and `margin` in `main.go`.
- Do not tune the model until it matches the published runs. It has no fitted numbers.
- It uses the Go standard library only.
