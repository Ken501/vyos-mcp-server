package server

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Ken501/vyos-mcp-server/internal/vyos"
)

// maxText is the most text one result holds. More would fill the assistant's context.
const maxText = 60_000

type none struct{}

// output is what an operational command printed.
type output struct {
	Command string `json:"command"`
	Output  string `json:"output"`
	Note    string `json:"note,omitempty"`
}

// run runs an operational command and hides the secrets in what it prints.
func (t *tools) run(ctx context.Context, op string, path ...string) (output, error) {
	out := output{Command: strings.Join(append([]string{op}, path...), " ")}
	if err := vyos.CheckOperational(path); err != nil {
		return out, err
	}
	var text string
	if err := t.router.Do(ctx, op, vyos.Request{"op": op, "path": path}, &text); err != nil {
		return out, err
	}
	out.Output, out.Note = shorten(strings.TrimRight(vyos.Redact(text), "\n "))
	return out, nil
}

// runAll runs several show commands. One that fails doesn't hide the others.
func (t *tools) runAll(ctx context.Context, commands ...string) (any, error) {
	var outs []output
	var failed []error
	for _, c := range commands {
		out, err := t.run(ctx, "show", strings.Fields(c)...)
		if err != nil {
			failed = append(failed, err)
			out.Note = "failed: " + err.Error()
		}
		outs = append(outs, out)
	}
	if len(failed) == len(commands) {
		return nil, errors.Join(failed...)
	}
	return map[string]any{"results": outs}, nil
}

// shorten cuts text at a line end.
func shorten(s string) (text, note string) {
	if len(s) <= maxText {
		return s, ""
	}
	cut := strings.LastIndexByte(s[:maxText], '\n')
	if cut < 0 {
		cut = maxText
	}
	return strings.ToValidUTF8(s[:cut], ""), fmt.Sprintf("Shortened: this is the first %d of %d characters. Ask for something more specific.", cut, len(s))
}

// checkShow keeps show from printing files and private keys. VyOS accepts shortened words,
// so a word counts when it could stand for one of these.
func (t *tools) checkShow(path []string) error {
	if len(path) == 0 {
		return errors.New("say what to show, for example: interfaces")
	}
	if strings.HasPrefix("file", path[0]) && t.Mode < Admin {
		return errors.New("showing files of the router needs admin mode")
	}
	for _, w := range path {
		for _, secret := range []string{"private-keys", "preshared-keys", "pre-shared-secrets"} {
			if len(w) > 3 && strings.HasPrefix(secret, w) {
				return errors.New("this would show a secret")
			}
		}
	}
	return nil
}

// simple is a read tool that runs fixed commands.
type simple struct{ name, title, description, commands string }

var simpleTools = []simple{
	{"get_system_status", "Get system status", "VyOS version, uptime and load, memory, disk space, and CPU of the router.", "version|system uptime|system memory|system storage|system cpu"},
	{"get_dhcp_leases", "Get DHCP leases", "Every DHCP lease the router gave out, with address, MAC address, host name and time left, and how full each pool is. IPv4 and IPv6.", "dhcp server leases|dhcp server statistics|dhcpv6 server leases"},
	{"get_neighbors", "Get neighbors", "Devices the router sees on its networks: ARP, IPv6 neighbors and LLDP.", "arp|ipv6 neighbors|lldp neighbors"},
	{"get_firewall", "Get firewall", "Firewall rules with their packet counters, and the groups they use.", "firewall|firewall group"},
	{"get_nat", "Get NAT", "Source and destination NAT rules, with how much traffic matched them.", "nat source rules|nat destination rules|nat source statistics|nat destination statistics"},
	{"get_vpn_status", "Get VPN status", "State of the VPNs: IPsec connections, WireGuard and OpenVPN interfaces.", "vpn ipsec sa|interfaces wireguard|interfaces openvpn"},
	{"get_routing_protocols", "Get routing protocols", "Neighbors and state of BGP, OSPF and OSPFv3, and VRRP groups.", "bgp summary|ip ospf neighbor|ipv6 ospfv3 neighbor|vrrp"},
	{"get_dns_ntp_status", "Get DNS and time status", "Statistics of the DNS forwarder, and whether the clock is in sync.", "dns forwarding statistics|ntp"},
	{"list_images", "List images", "Installed VyOS versions, and which one runs and starts by default.", "system image"},
	{"list_containers", "List containers", "Containers on the router and their images.", "container|container image"},
	{"get_certificates", "Get certificates", "Certificates and CAs on the router, with their expiry dates.", "pki"},
}

func (t *tools) addRead() {
	for _, s := range simpleTools {
		add(t, ReadOnly, reads, s.name, s.title, s.description, func(ctx context.Context, _ none) (any, error) {
			return t.runAll(ctx, strings.Split(s.commands, "|")...)
		})
	}

	type interfacesIn struct {
		Name string `json:"name,omitempty" jsonschema:"one interface, for example eth0; empty lists all"`
		Type string `json:"type,omitempty" jsonschema:"its type when the name doesn't tell, for example ethernet, wireguard, bridge, pppoe"`
	}
	add(t, ReadOnly, reads, "get_interfaces", "Get interfaces", "All interfaces with address, MAC address, state and description, and their traffic and error counters; or the details of one.",
		func(ctx context.Context, in interfacesIn) (any, error) {
			if in.Name == "" {
				return t.runAll(ctx, "interfaces", "interfaces counters")
			}
			typ := in.Type
			if typ == "" {
				if typ = interfaceType(in.Name); typ == "" {
					return nil, fmt.Errorf("can't tell the type of %q: set type", in.Name)
				}
			}
			return t.run(ctx, "show", "interfaces", typ, in.Name)
		})

	type routesIn struct {
		Destination string `json:"destination,omitempty" jsonschema:"address or prefix to look up, for example 192.0.2.10; empty shows the whole tables"`
		VRF         string `json:"vrf,omitempty"`
	}
	add(t, ReadOnly, reads, "get_routes", "Get routes", "The routing tables, or the route the router takes to one destination.",
		func(ctx context.Context, in routesIn) (any, error) {
			vrf := ""
			if in.VRF != "" {
				vrf = " vrf " + in.VRF
			}
			switch {
			case strings.Contains(in.Destination, ":"):
				return t.runAll(ctx, "ipv6 route"+vrf+" "+in.Destination)
			case in.Destination != "":
				return t.runAll(ctx, "ip route"+vrf+" "+in.Destination)
			}
			return t.runAll(ctx, "ip route"+vrf, "ipv6 route"+vrf)
		})

	type connectionsIn struct {
		Contains string `json:"contains,omitempty" jsonschema:"only lines with this text, for example an address or port"`
		IPv6     bool   `json:"ipv6,omitempty"`
		Limit    int    `json:"limit,omitempty" jsonschema:"most connections to return; default 200"`
	}
	add(t, ReadOnly, reads, "get_connections", "Get connections", "Connections that pass through the router now, with addresses, ports, protocol and state.",
		func(ctx context.Context, in connectionsIn) (any, error) {
			family := "ipv4"
			if in.IPv6 {
				family = "ipv6"
			}
			return t.filtered(ctx, in.Contains, orDefault(in.Limit, 200, 2000), 2, false, "conntrack", "table", family)
		})

	type logsIn struct {
		Lines    int    `json:"lines,omitempty" jsonschema:"how many of the newest lines to look at; default 200, at most 5000"`
		Contains string `json:"contains,omitempty" jsonschema:"only lines with this text; letter case doesn't matter"`
		Topic    string `json:"topic,omitempty" jsonschema:"only one part's log, as show log takes it, for example dhcp server, firewall, vpn ipsec, dns forwarding, https"`
	}
	add(t, ReadOnly, reads, "get_logs", "Get logs", "The router's log, newest lines. Search it with contains, or read one part's log with topic.",
		func(ctx context.Context, in logsIn) (any, error) {
			lines := orDefault(in.Lines, 200, 5000)
			path := append([]string{"log"}, strings.Fields(in.Topic)...)
			if in.Topic == "" {
				path = append(path, "tail", strconv.Itoa(lines))
			}
			return t.filtered(ctx, in.Contains, lines, 0, in.Topic != "", path...)
		})

	add(t, ReadOnly, reads, "get_config", "Get configuration", "The running configuration, or a part of it, as set commands or JSON. Passwords and keys are hidden.", t.getConfig)

	type searchIn struct {
		Contains []string `json:"contains" jsonschema:"texts that a command must all contain, for example an address, an interface or a rule number; letter case doesn't matter"`
	}
	add(t, ReadOnly, reads, "search_config", "Search configuration", "Find where something is configured: every set command that contains all the texts.",
		func(ctx context.Context, in searchIn) (any, error) {
			if len(in.Contains) == 0 {
				return nil, errors.New("contains needs at least one text")
			}
			lines, err := t.commands(ctx)
			if err != nil {
				return nil, err
			}
			found := []string{}
			for _, l := range lines {
				l = vyos.Redact(l) // before the search, so that it can't be used to guess a secret
				if !slices.ContainsFunc(in.Contains, func(s string) bool { return !containsFold(l, s) }) {
					found = append(found, l)
				}
			}
			text, note := shorten(strings.Join(found, "\n"))
			return map[string]any{"count": len(found), "commands": text, "note": note}, nil
		})

	type historyIn struct {
		Revision *int `json:"revision,omitempty" jsonschema:"show what this revision changed; 0 is the newest. Empty lists the revisions"`
	}
	add(t, ReadOnly, reads, "get_config_history", "Get configuration history", "Past changes to the configuration: when, by whom and how, or exactly what one of them changed.",
		func(ctx context.Context, in historyIn) (any, error) {
			if in.Revision == nil {
				return t.run(ctx, "show", "system", "commit")
			}
			if *in.Revision < 0 {
				return nil, errors.New("revision can't be negative")
			}
			return t.run(ctx, "show", "system", "commit", "diff", strconv.Itoa(*in.Revision))
		})

	type previewIn struct {
		Commands []string `json:"commands" jsonschema:"set, delete and comment commands, as for configure"`
	}
	add(t, ReadOnly, reads, "preview_changes", "Preview changes", "What configure commands would add and remove, compared with the running configuration, and which mode they need. Changes nothing. The router itself checks the commands only when configure sends them.",
		func(ctx context.Context, in previewIn) (any, error) { return t.preview(ctx, in.Commands) })

	type showIn struct {
		Command string `json:"command" jsonschema:"what to show, without the word show, for example interfaces ethernet eth0"`
	}
	add(t, ReadOnly, reads, "show", "Show", "Run any VyOS show command, for what no other tool covers.",
		func(ctx context.Context, in showIn) (any, error) {
			path := strings.Fields(in.Command)
			if len(path) > 0 && path[0] == "show" {
				path = path[1:]
			}
			if err := t.checkShow(path); err != nil {
				return nil, err
			}
			return t.run(ctx, "show", path...)
		})
}

// filtered runs a show command and keeps the lines with a text. The first header lines
// always stay. newest keeps the last lines rather than the first.
func (t *tools) filtered(ctx context.Context, contains string, limit, header int, newest bool, path ...string) (any, error) {
	if err := vyos.CheckOperational(path); err != nil {
		return nil, err
	}
	var text string
	if err := t.router.Do(ctx, "show", vyos.Request{"op": "show", "path": path}, &text); err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(vyos.Redact(text)), "\n")
	header = min(header, len(lines))
	kept := lines[header:]
	if contains != "" {
		kept = slices.DeleteFunc(slices.Clone(kept), func(l string) bool { return !containsFold(l, contains) })
	}
	out := output{Command: "show " + strings.Join(path, " ")}
	if total := len(kept); total > limit {
		if newest {
			kept = kept[total-limit:]
		} else {
			kept = kept[:limit]
		}
		out.Note = fmt.Sprintf("%d of %d matching lines.", limit, total)
	}
	var note string
	out.Output, note = shorten(strings.Join(append(slices.Clone(lines[:header]), kept...), "\n"))
	out.Note = strings.TrimSpace(out.Note + " " + note)
	return out, nil
}

type configIn struct {
	Path   string `json:"path,omitempty" jsonschema:"part of the configuration, for example service dhcp-server; empty means everything"`
	Format string `json:"format,omitempty" jsonschema:"commands (the default) for set commands, or json"`
}

func (t *tools) getConfig(ctx context.Context, in configIn) (any, error) {
	path, err := vyos.Words(in.Path)
	if err != nil {
		return nil, err
	}
	switch in.Format {
	case "json":
		var tree any
		if err := t.router.Do(ctx, "retrieve", vyos.Request{"op": "showConfig", "path": path}, &tree); err != nil {
			return nil, err
		}
		return map[string]any{"path": in.Path, "config": vyos.RedactTree(path, tree)}, nil
	case "", "commands":
		lines, err := t.commands(ctx)
		if err != nil {
			return nil, err
		}
		found := under(lines, path)
		if len(found) == 0 {
			return nil, fmt.Errorf("nothing is configured under %q", in.Path)
		}
		text, note := shorten(vyos.Redact(strings.Join(found, "\n")))
		return map[string]any{"path": in.Path, "count": len(found), "commands": text, "note": note}, nil
	}
	return nil, fmt.Errorf("unknown format %q: use commands or json", in.Format)
}

// commands returns the running configuration as set commands, secrets included.
func (t *tools) commands(ctx context.Context) ([]string, error) {
	var text string
	if err := t.router.Do(ctx, "show", vyos.Request{"op": "show", "path": []string{"configuration", "commands"}}, &text); err != nil {
		return nil, err
	}
	var lines []string
	for l := range strings.Lines(text) {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "set ") {
			lines = append(lines, l)
		}
	}
	return lines, nil
}

// under returns the set commands at or below a path.
func under(lines, path []string) []string {
	var found []string
	for _, l := range lines {
		words, err := vyos.Words(l)
		if err == nil && len(words) > len(path) && slices.Equal(words[1:len(path)+1], path) {
			found = append(found, l)
		}
	}
	return found
}

// interfaceType tells an interface's type from how VyOS names it.
func interfaceType(name string) string {
	base, _, _ := strings.Cut(name, ".")
	switch strings.TrimRight(base, "0123456789") {
	case "eth", "lan":
		return "ethernet"
	case "bond":
		return "bonding"
	case "br":
		return "bridge"
	case "dum":
		return "dummy"
	case "lo":
		return "loopback"
	case "wg":
		return "wireguard"
	case "vtun":
		return "openvpn"
	case "tun":
		return "tunnel"
	case "vti":
		return "vti"
	case "vxlan":
		return "vxlan"
	case "pppoe":
		return "pppoe"
	case "wlan":
		return "wireless"
	case "wwan":
		return "wwan"
	case "veth":
		return "virtual-ethernet"
	case "macsec":
		return "macsec"
	case "peth":
		return "pseudo-ethernet"
	}
	return ""
}

func containsFold(s, sub string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(sub))
}

// orDefault returns value, or def when value isn't set, and at most limit.
func orDefault(value, def, limit int) int {
	if value <= 0 {
		return def
	}
	return min(value, limit)
}
