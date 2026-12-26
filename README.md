# vyos-mcp-server

An [MCP](https://modelcontextprotocol.io) server that lets AI assistants such as Claude,
Cursor and GitHub Copilot work with a [VyOS](https://vyos.io) router. Ask things like:

- "Which devices got an address today, and is the pool nearly full?"
- "Why can't 192.0.2.10 reach the internet? Look at the firewall, NAT and routes."
- "Forward port 443 to 192.0.2.20, and check that it works before you keep it."

**What makes it useful**

- **Changes that undo themselves.** The router goes back by itself unless the assistant
  confirms a change in time, so a mistake that cuts you off heals.
- **Safe by default.** It starts [read-only](docs/configuration.md#modes). You choose how much
  more it may do, and calls that can interrupt the network must name the router.
- **The whole router.** Friendly tools for everyday questions, any `show` command, the whole
  configuration, and in the highest mode images, containers, certificates and power.
- **Secrets stay hidden.** Passwords and keys are removed from what the assistant reads.
- **One small program**, for Linux, macOS, Windows, Docker and Kubernetes.

## Get started

1. [Turn on the router's API](docs/setup.md), with a key and the certificate's fingerprint.
2. Install the server:

   | Way | Runs | Page |
   | --- | --- | --- |
   | Program | on your computer, started by your AI client | [Binary or `go install`](docs/install/binary.md) |
   | Docker | on your computer, or on a server with Compose | [Docker](docs/install/docker.md) |
   | Kubernetes | as a shared server | [Helm](docs/install/kubernetes.md) |
   | systemd | as a shared server | [systemd](docs/install/systemd.md) |

3. [Connect your client](docs/clients.md): Claude Code, Claude Desktop, VS Code, Cursor.

Already installed? [Update to a new version](docs/install/update.md).

## Documentation

- [Configuration](docs/configuration.md): every setting, and the four modes
- [Tools](docs/reference/tools.md): what the assistant can call
- [Security](docs/security.md): what protects your router, and what doesn't
- [Troubleshooting](docs/troubleshooting.md)
- [Development](docs/development.md)

## Status

Early: `v0.x` may change between releases. The tools were tried by hand against VyOS rolling
2026.12.24 in a container; the automatic tests use a simulated router. Not tested yet:
installing an image, importing certificates, a VPN or routing protocol with real neighbors,
and other VyOS versions. Older ones may lack calls, and then the server says so.

## Versioning

Releases follow [semantic versioning](https://semver.org). Merging a pull request releases
the version its label asks for: `release:major`, `release:minor`, `release:patch` (the
default) or `release:skip` for none. Each release publishes the image, the chart and the
binaries.

## License

[GPL-3.0](LICENSE). This project is not affiliated with VyOS Networks.
