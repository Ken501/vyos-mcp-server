# Security

An AI assistant makes mistakes, and text it reads can trick it. A router is a bad place for
either, so plan for both.

## What protects your router

1. **The mode.** Tools beyond it don't exist. In `read-only` mode, the server's connection to the
   router can't send anything but reads.
2. **Changes that undo themselves** unless they are
   [confirmed in time](reference/tools.md#how-a-change-works).
3. **Protected parts** of the configuration, such as logins and SSH, need `admin` mode.
4. **Confirmation** with the router's host name for calls that can interrupt the network.
5. **Your client's own question** before it runs a tool. Tools are marked as reading, changing or
   destructive, so clients can ask about the right ones. Don't switch this off for tools that
   change something.

## The API key is all-powerful

VyOS can't limit a key. Whoever has it controls the router, whatever this server's mode is. So:

- Let only the server's address use the API, with `allow-client`, and never the internet.
- Give the server its own key, so that you can remove it without touching others.
- Keep the key in a file or a Secret, not in a client's settings that you share.
- Set the certificate's fingerprint. The server refuses a certificate it has no reason to trust.

If an assistant can run commands on the computer that holds the key, it could read the key and go
around the mode. Then run the server elsewhere, as a shared server.

## Prompt injection

Host names in DHCP leases, descriptions and logs can hold text written by someone else, and an
assistant may mistake it for instructions. The server tells the assistant to treat it as data.
That helps, but it is no guarantee. If people you don't trust can join your network, prefer
`read-only`.

## Secrets

- The server removes passwords, keys, SNMP communities and tokens from what it **reads**. It
  recognizes them by the setting's name and by the form of private keys. A password someone wrote
  in a description stays visible.
- `generate` shows new private keys, because the router shows them only once. The assistant and
  its provider see them.
- The log names every change, without its secrets.
- What the assistant reads goes to its provider: addresses, host names, firewall rules.

## The HTTP server

- It has one access token for everyone, compared in constant time. Whoever has it can do
  whatever the server can.
- It refuses to listen beyond this computer without an access token.
- It refuses requests that a web page on another site makes through your browser.
- It speaks plain HTTP unless you give it a certificate. Beyond one computer, use HTTPS.
- It doesn't limit how many requests a client sends. Don't put it on the internet.

To report a vulnerability, see [SECURITY.md](../SECURITY.md).
