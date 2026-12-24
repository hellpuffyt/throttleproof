# How the pictures were made

`tools/screenshots.py` builds the program, runs the commands below and draws what they print. Nothing is edited.

```sh
uv run --with pillow==12.0.0 python tools/screenshots.py
```

It needs macOS for its font Menlo, and Docker for the second picture. `IMAGE` chooses another container image, as in
`scripts/validate.sh`.

| Picture | Command |
|---|---|
| `predict-*.png` | `throttleproof predict --cpu-ms 120 --rps 1.5 --threads 2 --split 2 --limit 0.6 --target-p99 300` |
| `kernel-*.png` | `scripts/validate.sh 40 100 0 --cpu-ms 120 --rps 1.5 --threads 2 --split 2` |
| `social-preview.png` | `throttleproof predict --cpu-ms 120 --rps 1.5 --threads 2 --split 2 --limit 0.6` |

The predictions are the same every time. The real times in `kernel-*.png` change with every run: this was one run on a
busy laptop (load about 50 on 10 cores), not a chosen one. They were
made before `burn` judged p99, so their last line says only "close: within 10 points". Today `burn` would call this
run's p99 "not close".
