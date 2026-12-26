# Troubleshooting

**`certificate signed by unknown authority`**: VyOS signed its certificate itself. Set
[`VYOS_CERT_SHA256`](setup.md#3-get-the-certificates-fingerprint).

**`the router's certificate has the fingerprint ...`**: the certificate changed, for example
after the router was installed again. Read the fingerprint on the router before you trust the new
one.

**`VyOS answered 401`**: the API key is wrong.

**`VyOS answered 403`**: this computer's address isn't in `service https allow-client`.

**`VyOS answered 404`**: the REST API is off (`set service https api rest`), or this VyOS version
doesn't have the call.

**`reach the router: ... connection refused` or a timeout**: the API is off, listens on another
address, or a firewall rule blocks it.

**The router rebooted after a change**: nobody called `confirm_changes` in time, and VyOS undoes
changes [by a reboot](setup.md#4-choose-how-the-router-undoes-a-change) unless told otherwise.

**A change is gone after a reboot**: it was never saved. `confirm_changes` saves by default;
after a change with `undo_in_minutes` 0, use `save_config`.

**The API stops working after an automated run**: the tool that owns the router's configuration
removed the API settings. Add them there.

**A show command fails with a Python error**: that comes from VyOS. Try another command for the
same thing, or try again.

**The assistant lacks a tool**: the [mode](configuration.md#modes) doesn't allow it. Restart the
client after changing it.

**The client can't start the server**: run the same command in a terminal. It prints what is
wrong, or waits for input if all is well. `--log-level debug` tells more.

**The HTTP server answers 401**: the access token is missing or wrong.
