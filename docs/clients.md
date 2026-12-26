# Connect your client

Either the client starts the server on your computer, or it connects to a shared server. These
examples use `read-only` mode; for another [mode](configuration.md#modes), change `--mode`.

## Started on your computer

### Claude Code

```bash
claude mcp add vyos \
  --env VYOS_URL=https://vyos.example.com \
  --env VYOS_API_KEY='<key>' \
  --env VYOS_CERT_SHA256='<fingerprint>' \
  -- vyos-mcp-server --mode read-only
```

This adds it to the current project, for you only. Put `--scope user` before `vyos` to use
it in all your projects. Check it with `claude mcp list`.

### Claude Desktop

Open Settings → Developer → Edit Config, add this, and restart the app:

```json
{
  "mcpServers": {
    "vyos": {
      "command": "vyos-mcp-server",
      "args": ["--mode", "read-only"],
      "env": {
        "VYOS_URL": "https://vyos.example.com",
        "VYOS_API_KEY": "<key>",
        "VYOS_CERT_SHA256": "<fingerprint>"
      }
    }
  }
}
```

If the app doesn't find the program, use its full path as `command`. On Windows, write
backslashes twice: `"C:\\Tools\\vyos-mcp-server.exe"`.

### Cursor

The same as for Claude Desktop, in `~/.cursor/mcp.json`. To keep the key out of the file,
write `"${env:VYOS_API_KEY}"` and set that variable before Cursor starts.

### VS Code

In `.vscode/mcp.json`. VS Code asks for the key, so it isn't in the file:

```json
{
  "inputs": [
    { "type": "promptString", "id": "vyos-key", "description": "VyOS API key", "password": true }
  ],
  "servers": {
    "vyos": {
      "type": "stdio",
      "command": "vyos-mcp-server",
      "args": ["--mode", "read-only"],
      "env": {
        "VYOS_URL": "https://vyos.example.com",
        "VYOS_API_KEY": "${input:vyos-key}",
        "VYOS_CERT_SHA256": "<fingerprint>"
      }
    }
  }
}
```

### Any other client

Run `vyos-mcp-server` with the same environment variables. It speaks MCP over standard input
and output.

## A shared server

For a server on [Kubernetes](install/kubernetes.md), [Docker Compose](install/docker.md) or
[systemd](install/systemd.md). It holds the API key; clients only need its address and
access token.

### Claude Code

```bash
claude mcp add --transport http vyos https://mcp.example.com/mcp \
  --header "Authorization: Bearer <access token>"
```

### Cursor

```json
{
  "mcpServers": {
    "vyos": {
      "url": "https://mcp.example.com/mcp",
      "headers": { "Authorization": "Bearer <access token>" }
    }
  }
}
```

### VS Code

```json
{
  "inputs": [
    { "type": "promptString", "id": "vyos-access", "description": "Access token", "password": true }
  ],
  "servers": {
    "vyos": {
      "type": "http",
      "url": "https://mcp.example.com/mcp",
      "headers": { "Authorization": "Bearer ${input:vyos-access}" }
    }
  }
}
```

Clients that can only sign in with OAuth can't use a shared server yet.
