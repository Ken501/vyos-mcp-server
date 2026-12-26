package server

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/Ken501/vyos-mcp-server/internal/vyos"
)

var host = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.:_-]{0,252}$`)

type operation struct {
	Command string `json:"command" jsonschema:"the command without its first word"`
	Confirm string `json:"confirm,omitempty" jsonschema:"the router's host name, after the user agreed"`
}

// operational runs a command of an operational endpoint, such as reset.
func (t *tools) operational(ctx context.Context, op, command string) (any, error) {
	path := strings.Fields(command)
	if len(path) > 0 && path[0] == op {
		path = path[1:]
	}
	if len(path) == 0 {
		return nil, fmt.Errorf("say what to %s", op)
	}
	t.logChange(op, strings.Join(path, " "))
	return t.run(ctx, op, path...)
}

func (t *tools) addOperate() {
	type pingIn struct {
		Host  string `json:"host" jsonschema:"address or name"`
		Count int    `json:"count,omitempty" jsonschema:"packets to send, at most 10; default 4"`
		VRF   string `json:"vrf,omitempty"`
	}
	// These send traffic to an address the assistant chooses, so they aren't read-only.
	add(t, Operate, changes, "ping", "Ping", "Ping a host from the router.",
		func(ctx context.Context, in pingIn) (any, error) {
			return t.probe(ctx, "ping", in.Host, in.VRF, vyos.Request{"count": orDefault(in.Count, 4, 10)})
		})
	type traceIn struct {
		Host string `json:"host" jsonschema:"address or name"`
		VRF  string `json:"vrf,omitempty"`
	}
	add(t, Operate, changes, "traceroute", "Traceroute", "Show the way packets take from the router to a host.",
		func(ctx context.Context, in traceIn) (any, error) {
			return t.probe(ctx, "traceroute", in.Host, in.VRF, vyos.Request{})
		})

	add(t, Operate, disrupts, "reset", "Reset", "Run a VyOS reset command, for example `ip bgp 192.0.2.11`, `vpn ipsec site-to-site peer branch` or `dns forwarding all`. It drops the connections or state it names.",
		func(ctx context.Context, in operation) (any, error) {
			if err := t.checkConfirm(ctx, in.Confirm); err != nil {
				return nil, err
			}
			return t.operational(ctx, "reset", in.Command)
		})
	add(t, Operate, disrupts, "reconnect", "Reconnect", "Bring a dial-up interface down and up again, for example `interface pppoe0`.",
		func(ctx context.Context, in operation) (any, error) {
			if err := t.checkConfirm(ctx, in.Confirm); err != nil {
				return nil, err
			}
			return t.operational(ctx, "reconnect", in.Command)
		})
	add(t, Operate, disrupts, "renew", "Renew", "Renew an address the router got by DHCP, for example `dhcp interface eth0`. Needs a recent VyOS version.",
		func(ctx context.Context, in operation) (any, error) {
			if err := t.checkConfirm(ctx, in.Confirm); err != nil {
				return nil, err
			}
			return t.operational(ctx, "renew", in.Command)
		})
}

func (t *tools) probe(ctx context.Context, op, target, vrf string, body vyos.Request) (any, error) {
	if !host.MatchString(target) || (vrf != "" && !host.MatchString(vrf)) {
		return nil, errors.New("that isn't a valid host or VRF")
	}
	body["op"], body["host"] = op, target
	if vrf != "" {
		body["vrf"] = vrf
	}
	t.logChange(op, target)
	var text string
	if err := t.router.Do(ctx, op, body, &text); err != nil {
		return nil, err
	}
	out := output{Command: op + " " + target}
	out.Output, out.Note = shorten(strings.TrimSpace(text))
	return out, nil
}

func (t *tools) addAdmin() {
	type generateIn struct {
		Command string `json:"command" jsonschema:"what to generate, for example pki wireguard key-pair"`
	}
	add(t, Admin, changes, "generate", "Generate", "Run a VyOS generate command, for example `pki wireguard key-pair`. The result shows new private keys in full, because the router shows them only once: the assistant and its provider see them.",
		func(ctx context.Context, in generateIn) (any, error) {
			path := strings.Fields(in.Command)
			if len(path) > 0 && path[0] == "generate" {
				path = path[1:]
			}
			if len(path) == 0 {
				return nil, errors.New("say what to generate")
			}
			if err := vyos.CheckOperational(path); err != nil {
				return nil, err
			}
			t.logChange("generate", strings.Join(path, " "))
			var text string
			if err := t.router.Do(ctx, "generate", vyos.Request{"op": "generate", "path": path}, &text); err != nil {
				return nil, err
			}
			return output{Command: "generate " + strings.Join(path, " "), Output: text}, nil
		})

	type loadIn struct {
		Backup  string `json:"backup,omitempty" jsonschema:"name of a backup made with save_config"`
		Config  string `json:"config,omitempty" jsonschema:"or the configuration itself, in VyOS's format with braces, each setting on its own line"`
		UndoIn  *int   `json:"undo_in_minutes,omitempty" jsonschema:"as for configure"`
		Confirm string `json:"confirm,omitempty" jsonschema:"the router's host name, after the user agreed"`
	}
	load := func(op string) func(context.Context, loadIn) (any, error) {
		return func(ctx context.Context, in loadIn) (any, error) {
			body := vyos.Request{"op": op}
			switch {
			case (in.Backup == "") == (in.Config == ""):
				return nil, errors.New("set either backup or config")
			case in.Backup != "":
				file, err := backupFile(in.Backup)
				if err != nil {
					return nil, err
				}
				body["file"] = file
			case strings.Contains(in.Config, "[redacted]"):
				return nil, errors.New("the configuration contains [redacted], which stands for a hidden secret")
			default:
				body["string"] = in.Config
			}
			if err := t.checkConfirm(ctx, in.Confirm); err != nil {
				return nil, err
			}
			undo, err := t.undoTime(ctx, in.UndoIn, in.Confirm)
			if err != nil {
				return nil, err
			}
			return t.commit(ctx, "config-file", body, undo, op, in.Backup)
		}
	}
	add(t, Admin, disrupts, "load_config", "Load a configuration", "Replace the WHOLE configuration with a backup or a given one. What it lacks is deleted, this API's settings included. The router undoes it unless confirm_changes follows.", load("load"))
	add(t, Admin, disrupts, "merge_config", "Merge a configuration", "Add a backup's or a given configuration to the running one. The router undoes it unless confirm_changes follows.", load("merge"))

	type imageIn struct {
		Action  string `json:"action" jsonschema:"add, delete or set_default"`
		URL     string `json:"url,omitempty" jsonschema:"for add: https address of the ISO"`
		Name    string `json:"name,omitempty" jsonschema:"for delete and set_default: the image's name from list_images"`
		Confirm string `json:"confirm,omitempty" jsonschema:"the router's host name, after the user agreed"`
	}
	add(t, Admin, disrupts, "manage_image", "Manage images", "Install another VyOS version from an ISO, delete one, or choose which one starts at the next reboot. Installing takes minutes.",
		func(ctx context.Context, in imageIn) (any, error) {
			body := vyos.Request{"op": in.Action}
			switch in.Action {
			case "add":
				if u, err := url.Parse(in.URL); err != nil || u.Scheme != "https" || u.Host == "" {
					return nil, errors.New("url must be an https address")
				}
				body["url"] = in.URL
			case "delete", "set_default":
				if !host.MatchString(in.Name) {
					return nil, errors.New("name must be an image from list_images")
				}
				body["name"] = in.Name
			default:
				return nil, errors.New("action must be add, delete or set_default")
			}
			return t.long(ctx, "image", body, in.Confirm, in.Action+" "+in.URL+in.Name)
		})

	type containerIn struct {
		Action  string `json:"action" jsonschema:"add or delete"`
		Name    string `json:"name" jsonschema:"image, for example docker.io/library/nginx:1.29"`
		Confirm string `json:"confirm,omitempty" jsonschema:"the router's host name, after the user agreed"`
	}
	add(t, Admin, disrupts, "manage_container_image", "Manage container images", "Download a container image to the router, or delete one. The containers themselves are configuration: `container name …`.",
		func(ctx context.Context, in containerIn) (any, error) {
			if in.Action != "add" && in.Action != "delete" {
				return nil, errors.New("action must be add or delete")
			}
			if in.Name == "" || strings.HasPrefix(in.Name, "-") || vyos.CheckOperational([]string{in.Name}) != nil {
				return nil, errors.New("name must be a container image")
			}
			return t.long(ctx, "container-image", vyos.Request{"op": in.Action, "name": in.Name}, in.Confirm, in.Action+" "+in.Name)
		})

	type importIn struct {
		Command    string `json:"command" jsonschema:"for example certificate web file /config/auth/web.pem; the file must be on the router already"`
		Passphrase string `json:"passphrase,omitempty" jsonschema:"of an encrypted private key"`
		Confirm    string `json:"confirm,omitempty" jsonschema:"the router's host name, after the user agreed"`
	}
	add(t, Admin, disrupts, "import_pki", "Import a certificate or key", "Import a certificate or key from a file on the router into its configuration.",
		func(ctx context.Context, in importIn) (any, error) {
			path := append([]string{"pki"}, strings.Fields(strings.TrimPrefix(in.Command, "pki "))...)
			if err := vyos.CheckOperational(path); err != nil {
				return nil, err
			}
			body := vyos.Request{"op": "import-pki", "path": path}
			if in.Passphrase != "" {
				body["passphrase"] = in.Passphrase
			}
			return t.long(ctx, "import-pki", body, in.Confirm, strings.Join(path, " "))
		})

	type powerIn struct {
		Action  string `json:"action" jsonschema:"reboot, poweroff or cancel_reboot"`
		In      int    `json:"in_minutes,omitempty" jsonschema:"for reboot and poweroff: wait this long; default at once"`
		Confirm string `json:"confirm,omitempty" jsonschema:"the router's host name, after the user agreed"`
	}
	add(t, Admin, disrupts, "power", "Reboot or power off", "Reboot the router or power it off. The network is down meanwhile, and unsaved changes are lost. After poweroff, someone has to switch it on.",
		func(ctx context.Context, in powerIn) (any, error) {
			op, when := in.Action, []string{"now"}
			switch {
			case in.Action == "cancel_reboot":
				op, when = "reboot", []string{"cancel"}
			case in.Action != "reboot" && in.Action != "poweroff":
				return nil, errors.New("action must be reboot, poweroff or cancel_reboot")
			case in.In < 0 || in.In > 1440:
				return nil, errors.New("in_minutes must be between 0 and 1440")
			case in.In > 0:
				when = []string{"in", fmt.Sprint(in.In)}
			}
			return t.long(ctx, op, vyos.Request{"op": op, "path": when}, in.Confirm, strings.Join(when, " "))
		})
}

// long makes a call that needs confirmation and may take minutes.
func (t *tools) long(ctx context.Context, endpoint string, body vyos.Request, confirm, details string) (any, error) {
	if err := t.checkConfirm(ctx, confirm); err != nil {
		return nil, err
	}
	t.logChange(endpoint, details)
	var answer any
	if err := t.router.DoLong(ctx, endpoint, body, &answer); err != nil {
		return nil, err
	}
	text, _ := answer.(string)
	out := output{Command: endpoint + " " + details}
	out.Output, out.Note = shorten(strings.TrimSpace(vyos.Redact(text)))
	return out, nil
}
