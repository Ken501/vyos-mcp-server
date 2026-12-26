# Tools

A tool exists only if the server's [mode](../configuration.md#modes) allows it.

## Reading

| Tool | Shows |
| --- | --- |
| `get_system_status` | Version, uptime, load, memory, disk space |
| `get_interfaces` | All interfaces with addresses and counters, or one in detail |
| `get_neighbors` | ARP, IPv6 neighbors and LLDP |
| `get_dhcp_leases` | Leases, and how full each pool is |
| `get_routes` | The routing tables, or the route to one destination |
| `get_routing_protocols` | BGP, OSPF, OSPFv3 and VRRP |
| `get_firewall`, `get_nat` | Rules and how much traffic matched them |
| `get_connections` | Connections through the router now |
| `get_vpn_status` | IPsec, WireGuard and OpenVPN |
| `get_dns_ntp_status` | DNS forwarder and clock |
| `get_logs` | The log, searched or for one topic |
| `get_certificates`, `list_images`, `list_containers` | What is installed |
| `get_config` | The configuration or a part of it, as commands or JSON |
| `search_config` | Every command that contains some texts |
| `get_config_history` | Past changes, and what one of them changed |
| `preview_changes` | What commands would add and remove, before they are sent |
| `show` | Any other `show` command |

## From `operate` mode

| Tool | Does |
| --- | --- |
| `ping`, `traceroute` | Reach a host from the router |
| `reset` | Runs a `reset` command. Needs confirmation |
| `reconnect`, `renew` | Dial in again, or renew a DHCP address. Need confirmation, and a VyOS version that has them |

## From `manage` mode

| Tool | Does |
| --- | --- |
| `configure` | Sends `set`, `delete` and `comment` commands in one commit |
| `confirm_changes` | Keeps the change, and saves it |
| `save_config` | Saves the configuration, or a backup of it on the router |

## From `admin` mode

| Tool | Does |
| --- | --- |
| `load_config`, `merge_config` | Load a backup or a given configuration. Need confirmation |
| `generate` | Creates keys and certificates. Shows new private keys to the assistant |
| `manage_image`, `manage_container_image`, `import_pki` | Need confirmation |
| `power` | Reboots or powers off, at once or later, or cancels that. Needs confirmation |

## How a change works

1. `preview_changes` shows what the commands would do.
2. `configure` commits them and reports what really changed. A timer of 5 minutes starts.
3. The assistant checks that everything works, and calls `confirm_changes`.

Without step 3, the router [undoes the change](../setup.md#4-choose-how-the-router-undoes-a-change).
`undo_in_minutes` sets the time, up to 60. With 0 the change stays at once, which needs
confirmation.

VyOS commits changes to its own API settings only after it has answered. The server then waits
up to 90 seconds for them, and says so if they don't appear.

## Confirming dangerous calls

Calls that can interrupt the network or lose data have a `confirm` parameter, which must hold the
router's **host name**. It catches mix-ups between routers. It doesn't ask *you*: your client
does that, if you let it ask before running a tool.
