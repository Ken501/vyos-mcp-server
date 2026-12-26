# Install with Docker

The image is `ghcr.io/ken501/vyos-mcp-server`, for amd64 and arm64. `latest` is the newest
release; use a tag such as `v0.1.0` to stay on one.

## Started by your AI client

Nothing to install: use `docker` as the command in your client's settings. For Claude Code:

```bash
claude mcp add vyos \
  --env VYOS_URL=https://vyos.example.com \
  --env VYOS_API_KEY='<key>' \
  --env VYOS_CERT_SHA256='<fingerprint>' \
  -- docker run --rm -i -e VYOS_URL -e VYOS_API_KEY -e VYOS_CERT_SHA256 \
     ghcr.io/ken501/vyos-mcp-server:latest --mode read-only
```

`-i` is needed: the client talks to the server through its standard input.

## As a server, with Compose

Take [compose.yaml](../../deploy/compose.yaml) and [.env.example](../../deploy/.env.example):

```bash
base=https://raw.githubusercontent.com/Ken501/vyos-mcp-server/main/deploy
curl -fsSLO "$base/compose.yaml"
curl -fsSL -o .env "$base/.env.example"
chmod 600 .env
```

Fill in `.env`, then start it:

```bash
docker compose up -d
```

It listens on `http://127.0.0.1:8000/mcp`, and clients must send the access token from `.env`.

To reach it from other computers, put a reverse proxy with HTTPS in front. Without HTTPS, the
access token crosses the network readable.

## Next

[Connect your client](../clients.md). For later: [how to update](update.md).
