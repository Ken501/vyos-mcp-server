# Rules for working on this repository

For people and AI agents alike.

- Security, stability and performance come before features.
- `read-only` mode must never send anything but reads. A tool that changes something, or sends
  traffic to a host the assistant chooses, needs a higher mode. Loosening a mode, a protected part
  of the configuration or a confirmation needs a reason in the pull request.
- Every answer from the router goes through `vyos.Redact` or `vyos.RedactTree`. The one exception
  is `generate`, and its description says so.
- Errors say what to do next, because an assistant reads them.
- Never test on a router someone needs. Say plainly what wasn't tested.
- **The project improves itself:** when you use the server and find a bug, a confusing answer or a
  missing tool, open an issue, then fix it in its own pull request.
- [docs/development.md](docs/development.md) has the rules for issues, labels and pull requests.
  Changes to tools, flags or chart values update the docs in the same pull request.
- Every pull request gets exactly one label: `release:major`, `release:minor`, `release:patch` or
  `release:skip`.
- Bash only in workflow steps. `.github/workflows/release.yml` is shared with other repositories
  and stays byte-for-byte identical; don't edit it here.
- Never mention private infrastructure in code, docs, commits, issues or pull requests; examples
  use `vyos.example.com` and `192.0.2.0/24`.
