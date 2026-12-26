# Turn on the router's API

The server talks to the HTTP API of VyOS, which is off by default.

**An API key can do everything on the router.** VyOS has no read-only keys. Only this server's
[mode](configuration.md#modes) limits the assistant, so guard the key like the router's
password, and let few addresses use the API.

## 1. Create a key

```bash
openssl rand -hex 32
```

## 2. Configure the router

On the router, with its own address on the management network and the address of the computer
that runs this server:

```
configure
set service https api keys id mcp key '<the key>'
set service https api rest
set service https listen-address 192.0.2.1
set service https allow-client address 192.0.2.50
commit-confirm 5
```

Check that you still reach the router, then:

```
confirm
save
```

If VyOS doesn't know `api rest`, leave that line out: older versions turn the REST API on with
the key.

If a tool such as Ansible owns the router's configuration, add these lines there instead.
Otherwise it removes them at its next run.

## 3. Get the certificate's fingerprint

VyOS signs its certificate itself unless you gave it one. The server can accept exactly that
certificate. Read its fingerprint **on the router**, so that nobody in between can swap it:

```bash
openssl s_client -connect 192.0.2.1:443 </dev/null 2>/dev/null | openssl x509 -noout -fingerprint -sha256
```

Use what follows the `=` as `VYOS_CERT_SHA256`. If the router's certificate comes from your own
CA, set `VYOS_CA_FILE` instead. If a public CA signed it, you need neither.

## 4. Choose how the router undoes a change

A change that nobody confirms is undone. By default, VyOS does that by **rebooting** to its
saved configuration. It can also go back without a reboot:

```
set system config-management commit-confirm action reload
```

A reboot restores the router in more cases; a reload keeps the network up. The assistant is told
which one applies.

## Next

Install the server: [program](install/binary.md), [Docker](install/docker.md),
[Kubernetes](install/kubernetes.md) or [systemd](install/systemd.md).
