# Development

You need Go, and Docker for the chart's test. `make help` lists all commands.

```bash
make build test lint
make test-chart   # the Helm chart in a throwaway kind cluster
```

The tests use a simulated router. Try a change to how the server talks to VyOS on a real one as
well, in a VM or container you can throw away, never on a router someone needs. Say in the pull
request which VyOS version you used.

## Layout

| Path | Holds |
| --- | --- |
| `main.go` | Settings and startup |
| `internal/vyos` | The connection to the router, reading commands, hiding secrets |
| `internal/server` | The tools |
| `charts`, `deploy` | Helm chart, Compose file, systemd unit |
| `tools` | Versions of the linter and kind |

## Issues and pull requests

Every fix or feature has an issue, and its pull request says `Closes #N`. Fixes and features go in
separate pull requests. Labels: `bug`, `enhancement` or `documentation` for the kind, and exactly
one `release:*` on a pull request.

Found a bug, or missed a tool, while using the server? Open an issue, then fix it. That is how
this project grows.

## Dependencies

Dependabot opens pull requests each month for Go modules, the linter and kind, the Docker base
image, and GitHub Actions, and right away for security fixes.

## Notifications

The Notify workflow tells a Discord channel how CI, Release and Publish ended on `main`. Create a
webhook in the channel's settings and save its URL as the repository secret `WEBHOOK_URL`. Without
the secret, it does nothing.
