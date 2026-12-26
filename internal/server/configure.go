package server

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Ken501/vyos-mcp-server/internal/vyos"
)

const (
	defaultUndo = 5  // minutes
	maxUndo     = 60 // minutes
)

// parse reads configure commands and checks that the mode allows them.
func (t *tools) parse(lines []string) (cmds []vyos.Command, needs Mode, why string, err error) {
	if len(lines) == 0 {
		return nil, 0, "", errors.New("commands is empty")
	}
	needs = Manage
	for _, l := range lines {
		c, err := vyos.ParseCommand(strings.TrimSpace(l))
		if err != nil {
			return nil, 0, "", err
		}
		if strings.Contains(l, "[redacted]") {
			return nil, 0, "", errors.New("a command contains [redacted], which stands for a hidden secret: ask the user for the real value, or leave that setting alone")
		}
		if p := vyos.Protected(c.Path); p != "" && needs < Admin {
			needs, why = Admin, p
		}
		cmds = append(cmds, c)
	}
	return cmds, needs, why, nil
}

func (t *tools) preview(ctx context.Context, lines []string) (any, error) {
	cmds, needs, why, err := t.parse(lines)
	if err != nil {
		return nil, err
	}
	now, err := t.commands(ctx)
	if err != nil {
		return nil, err
	}
	type effect struct {
		Command string   `json:"command"`
		Effect  string   `json:"effect"`
		Removes []string `json:"removes,omitempty"`
		Next    []string `json:"already_there,omitempty"`
	}
	var effects []effect
	for _, c := range cmds {
		e := effect{Command: vyos.Redact(c.String())}
		at := under(now, c.Path)
		switch {
		case c.Op == "comment":
			e.Effect = "sets a comment"
		case c.Op == "delete" && len(at) == 0:
			e.Effect = "nothing: this isn't configured"
		case c.Op == "delete":
			e.Effect = fmt.Sprintf("removes %d setting(s)", len(at))
			e.Removes = redactAll(at)
		case len(at) > 0:
			e.Effect = "nothing: this is already configured"
		default:
			e.Effect = "adds this; if the setting takes only one value, it replaces the one below"
			e.Next = redactAll(under(now, c.Path[:len(c.Path)-1]))
			if len(e.Next) == 0 {
				e.Effect = "adds this"
			}
		}
		if n := len(e.Next); n > 20 {
			e.Next = append(e.Next[:20:20], fmt.Sprintf("… and %d more", n-20))
		}
		effects = append(effects, e)
	}
	out := map[string]any{"effects": effects, "needs_mode": needs.String(), "allowed": t.Mode >= needs}
	if why != "" {
		out["reason"] = fmt.Sprintf("%q decides who controls the router or runs programs on it", why)
	}
	return out, nil
}

func redactAll(lines []string) []string {
	if len(lines) == 0 {
		return nil
	}
	return strings.Split(vyos.Redact(strings.Join(lines, "\n")), "\n")
}

type configureIn struct {
	Commands []string `json:"commands" jsonschema:"set, delete and comment commands as VyOS writes them, for example: set interfaces ethernet eth1 description 'LAN'"`
	UndoIn   *int     `json:"undo_in_minutes,omitempty" jsonschema:"minutes until the router undoes the change unless confirm_changes is called: 1 to 60, default 5. 0 keeps the change at once, which needs confirm"`
	Confirm  string   `json:"confirm,omitempty" jsonschema:"the router's host name; only needed with undo_in_minutes 0"`
}

type changed struct {
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
	Pending bool     `json:"pending"`
	Next    string   `json:"next"`
	Message string   `json:"message,omitempty"`
}

func (t *tools) addConfigure() {
	add(t, Manage, disrupts, "configure", "Change the configuration",
		"Change the router's configuration with set, delete and comment commands, checked and committed together. The router undoes the change by itself unless confirm_changes follows in time, so a mistake that cuts you off heals. Returns what changed. Use preview_changes first.",
		func(ctx context.Context, in configureIn) (any, error) {
			cmds, needs, why, err := t.parse(in.Commands)
			if err != nil {
				return nil, err
			}
			if t.Mode < needs {
				return nil, fmt.Errorf("changing %q needs admin mode: it decides who controls the router or runs programs on it", why)
			}
			undo, err := t.undoTime(ctx, in.UndoIn, in.Confirm)
			if err != nil {
				return nil, err
			}
			details := make([]string, len(cmds))
			for i, c := range cmds {
				details[i] = c.String()
			}
			return t.commit(ctx, "configure", vyos.Request{"commands": cmds}, undo, details...)
		})

	type confirmIn struct {
		Save *bool `json:"save,omitempty" jsonschema:"also save the configuration, so that it survives a reboot; default true"`
	}
	add(t, Manage, changes, "confirm_changes", "Keep the changes",
		"Keep the changes that configure made, before the router undoes them, and save them. Check first that the router and the network work.",
		func(ctx context.Context, in confirmIn) (any, error) {
			t.logChange("confirm changes")
			var msg string
			if err := t.router.Do(ctx, "config-file", vyos.Request{"op": "confirm"}, &msg); err != nil {
				return nil, err
			}
			out := map[string]any{"kept": true, "saved": false, "message": strings.TrimSpace(msg)}
			if in.Save == nil || *in.Save {
				if err := t.save(ctx, ""); err != nil {
					return nil, fmt.Errorf("the changes are kept, but saving them failed, so a reboot would lose them: %w", err)
				}
				out["saved"] = true
			}
			return out, nil
		})

	type saveIn struct {
		Backup string `json:"backup,omitempty" jsonschema:"save a copy under this name instead, for example before-upgrade; it ends up in /config on the router"`
	}
	add(t, Manage, changes, "save_config", "Save the configuration",
		"Save the running configuration, so that it survives a reboot; or save a copy of it as a backup on the router. Don't save while a change waits for confirm_changes: the undo would then keep it.",
		func(ctx context.Context, in saveIn) (any, error) {
			file := ""
			if in.Backup != "" {
				var err error
				if file, err = backupFile(in.Backup); err != nil {
					return nil, err
				}
			}
			t.logChange("save the configuration", file)
			if err := t.save(ctx, file); err != nil {
				return nil, err
			}
			if file == "" {
				file = "/config/config.boot"
			}
			return map[string]any{"saved": file}, nil
		})
}

var backupName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// backupFile keeps copies apart from the files that VyOS itself uses.
func backupFile(name string) (string, error) {
	if !backupName.MatchString(name) {
		return "", errors.New("a backup's name takes letters, digits, dots, dashes and underscores, at most 64")
	}
	return "/config/mcp-" + strings.TrimSuffix(name, ".config") + ".config", nil
}

func (t *tools) save(ctx context.Context, file string) error {
	body := vyos.Request{"op": "save"}
	if file != "" {
		body["file"] = file
	}
	return t.router.Do(ctx, "config-file", body, nil)
}

// undoTime returns the minutes until the router undoes a change; 0 means never.
func (t *tools) undoTime(ctx context.Context, want *int, confirm string) (int, error) {
	if want != nil && *want == 0 {
		return 0, t.checkConfirm(ctx, confirm)
	}
	minutes := defaultUndo
	if want != nil {
		minutes = *want
	}
	if minutes < 1 || minutes > maxUndo {
		return 0, fmt.Errorf("undo_in_minutes must be between 1 and %d, or 0", maxUndo)
	}
	can, err := t.canUndo(ctx)
	if err != nil {
		return 0, err
	}
	if !can {
		return 0, errors.New("this VyOS version can't undo changes made through its API. Ask the user whether to go ahead without: undo_in_minutes 0, and confirm set to the router's host name")
	}
	return minutes, nil
}

// canUndo finds out whether the router knows commit-confirm. Versions that don't would
// ignore the field and keep the change, so ask with a value that only they accept. The
// request has no commands and changes nothing.
func (t *tools) canUndo(ctx context.Context) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.undo != nil {
		return *t.undo, nil
	}
	err := t.router.Do(ctx, "configure", vyos.Request{"commands": []vyos.Command{}, "confirm_time": "no number"}, nil)
	var refused *vyos.APIError
	if err != nil && (!errors.As(err, &refused) || (refused.StatusCode != 400 && refused.StatusCode != 422)) {
		return false, err
	}
	can := err != nil
	t.undo = &can
	return can, nil
}

// commit sends a change and reports the difference it made.
func (t *tools) commit(ctx context.Context, endpoint string, body vyos.Request, undo int, details ...string) (any, error) {
	// A change sent while another one is being committed can lose its undo.
	t.committing.Lock()
	defer t.committing.Unlock()
	before, err := t.commands(ctx)
	if err != nil {
		return nil, err
	}
	if undo > 0 {
		body["confirm_time"] = undo
	}
	t.logChange(endpoint, details...)
	var msg string
	if err := t.router.Do(ctx, endpoint, body, &msg); err != nil {
		var refused *vyos.APIError
		if !errors.As(err, &refused) {
			err = fmt.Errorf("%w. The change may have been made all the same: read the configuration before you try again", err)
		}
		return nil, err
	}
	out := changed{Pending: undo > 0, Message: strings.TrimSpace(withoutPerl(vyos.Redact(msg)))}
	after, err := t.commands(ctx)
	if strings.Contains(msg, "in the background") {
		var landed bool
		if after, landed = t.settle(ctx, before); !landed {
			out.Next = "The router commits this in the background, because it changes the API itself, and hasn't finished or has refused it. Read the configuration and get_logs before anything else, and send no other change until it is there. "
		}
		err = nil
	}
	if err != nil {
		out.Next = "The router accepted the change, but then stopped answering: " + err.Error() + ". "
	} else {
		out.Added, out.Removed = missing(after, before), missing(before, after)
	}
	if undo > 0 {
		out.Next += fmt.Sprintf("Check that everything works, then call confirm_changes within %d minute(s). Otherwise %s.", undo, t.undoAction(ctx))
	} else {
		out.Next += "Call save_config, or a reboot loses the change."
	}
	return out, nil
}

// How long to wait for a commit in the background, and between two looks.
var settleFor, settleEvery = 90 * time.Second, 2 * time.Second

// settle waits until the configuration differs from before. VyOS answers first and commits
// later when a change touches its API, which also restarts then, so errors are expected.
func (t *tools) settle(ctx context.Context, before []string) (after []string, landed bool) {
	for end := time.Now().Add(settleFor); time.Now().Before(end); {
		select {
		case <-ctx.Done():
			return before, false
		case <-time.After(settleEvery):
		}
		if now, err := t.commands(ctx); err == nil && !slices.Equal(now, before) {
			return now, true
		}
	}
	return before, false
}

// undoAction says what the router does with a change nobody confirmed.
func (t *tools) undoAction(ctx context.Context) string {
	var action string
	_ = t.router.Do(ctx, "retrieve", vyos.Request{"op": "returnValue", "path": []string{"system", "config-management", "commit-confirm", "action"}}, &action)
	if action == "reload" {
		return "the router goes back to the configuration before the change"
	}
	return "the router REBOOTS to its saved configuration"
}

// missing returns the lines of a that b doesn't have, without their secrets.
func missing(a, b []string) []string {
	have := make(map[string]bool, len(b))
	for _, l := range b {
		have[l] = true
	}
	out := []string{}
	for _, l := range a {
		if !have[l] {
			out = append(out, vyos.Redact(l))
		}
	}
	return out
}

// withoutPerl drops warnings about the locale that some versions print with every commit.
func withoutPerl(s string) string {
	lines := strings.Split(s, "\n")
	return strings.Join(slices.DeleteFunc(lines, func(l string) bool {
		l = strings.TrimSpace(l)
		return strings.HasPrefix(l, "perl: warning") || strings.HasPrefix(l, "LANG") || strings.HasPrefix(l, "LC_") || l == "are supported and installed on your system."
	}), "\n")
}
