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
  option for `cpu.max.burst`. That gives the image (`IMAGE`, by default a tag of Alpine and not a fixed digest) full
  access to the Docker host, so use one you trust. The script asks for a private cgroup namespace and changes only
  cgroups that it makes inside it.
- The script gives its containers a high CPU weight, so your other containers can be slower while it runs.
