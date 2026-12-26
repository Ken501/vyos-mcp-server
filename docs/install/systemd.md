# Install as a systemd service

A shared server on a Linux machine or VM that reaches the router's API. Not on the router
itself.

1. [Install the program](binary.md) as `/usr/local/bin/vyos-mcp-server`.
2. Write the settings:

   ```bash
   sudo install -d -m 700 /etc/vyos-mcp-server
   sudo install -m 600 /dev/null /etc/vyos-mcp-server/env
   sudoedit /etc/vyos-mcp-server/env
   ```

   ```ini
   VYOS_URL=https://vyos.example.com
   VYOS_API_KEY=<key>
   VYOS_CERT_SHA256=<fingerprint>
   # The access token clients must send. Create one with: openssl rand -hex 32
   VYOS_MCP_TOKEN=<access token>
   VYOS_MCP_MODE=read-only
   VYOS_MCP_LISTEN=127.0.0.1:8000
   ```

3. Start the [service](../../deploy/systemd/vyos-mcp-server.service):

   ```bash
   sudo curl -fsSL -o /etc/systemd/system/vyos-mcp-server.service \
     https://raw.githubusercontent.com/Ken501/vyos-mcp-server/main/deploy/systemd/vyos-mcp-server.service
   sudo systemctl daemon-reload
   sudo systemctl enable --now vyos-mcp-server
   ```

`journalctl -u vyos-mcp-server` shows the log. To reach the service from other computers,
put a reverse proxy with HTTPS in front of it.

Next: [connect your client](../clients.md#a-shared-server). For later: [how to update](update.md).
