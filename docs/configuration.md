# Configuration

Settings come from environment variables. Some also have a flag, which wins over the
variable. `vyos-mcp-server --help` lists them all.

## The router

| Variable | Meaning |
| --- | --- |
| `VYOS_URL` | Address of the API, for example `https://vyos.example.com`. Required |
| `VYOS_API_KEY` | The [API key](setup.md). Required, or: |
| `VYOS_API_KEY_FILE` | A file that holds the key |
| `VYOS_CERT_SHA256` | [Fingerprint](setup.md#3-get-the-certificates-fingerprint) of the router's certificate. Only that certificate is accepted |
| `VYOS_CA_FILE` | Instead: the CA that signed the router's certificate |
| `VYOS_INSECURE_SKIP_VERIFY` | `true` turns off certificate checks. Anyone on the network path can then steal the key, so prefer `VYOS_CERT_SHA256` |

One server works with one router. For several routers, run one server for each.

## Modes

`VYOS_MCP_MODE` or `--mode`. Each mode includes the ones before it:

| Mode | Allows |
| --- | --- |
| `read-only` (the default) | Reading: state, logs and configuration, without secrets |
| `operate` | Ping and traceroute; resetting connections and renewing addresses |
| `manage` | Changing and saving the configuration, except the parts below |
| `admin` | Everything else: loading whole configurations, images, containers, certificates, keys, files, power, and the protected parts of the configuration |

These parts decide who controls the router, or run programs on it. Changing them needs `admin`:
`container`, `pki`, `service https`, `service ssh`, `service event-handler`,
`system config-management`, `system login`, `system task-scheduler`, `openvpn-option`, and
every setting whose name ends in `script`.

## HTTP server

| Variable | Flag | Default | Meaning |
| --- | --- | --- | --- |
| `VYOS_MCP_TRANSPORT` | `--transport` | `stdio` | `http` to run as a shared server |
| `VYOS_MCP_LISTEN` | `--listen` | `127.0.0.1:8000` | Address to listen on. Anything but this computer needs an access token |
| `VYOS_MCP_TOKEN` | | | Access token that clients must send, at least 32 characters: `openssl rand -hex 32` |
| `VYOS_MCP_TOKEN_FILE` | | | A file that holds the access token |
| `VYOS_MCP_TLS_CERT`, `VYOS_MCP_TLS_KEY` | `--tls-cert`, `--tls-key` | | Certificate and key, to serve HTTPS |

MCP is at `/mcp`. `/healthz` answers `ok` without an access token.

## Logging

`VYOS_MCP_LOG_LEVEL` or `--log-level`: `debug`, `info` (the default), `warn` or `error`.
The log goes to standard error.
