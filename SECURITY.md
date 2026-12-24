# Security

## Reporting a problem

Use GitHub's private vulnerability reporting: the **Security** tab of this repository, then **Report a
vulnerability**. Please do not open a public issue for it. Only the latest version gets fixes.

## What to know

- `predict` only calculates. `check` reads three files of one cgroup: `cpu.max`, `cpu.max.burst` and `cpu.stat`.
  Neither writes a file, changes a limit or uses the network.
- `burn` really uses the CPU time you describe, for as long as you say. Do not run it in a container that
  serves users: it spends the same quota.
- `scripts/validate.sh` starts containers. A run with a burst starts a `--privileged` one, because Docker has no
  option for `cpu.max.burst`. It changes only a cgroup that it makes inside that container.
