package vyos

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// Command is one configuration command: set, delete or comment.
type Command struct {
	Op    string   `json:"op"`
	Path  []string `json:"path"`
	Value string   `json:"value,omitempty"`
}

// ParseCommand reads a command as VyOS prints and accepts it, for example
//
//	set interfaces ethernet eth1 description 'My LAN'
func ParseCommand(line string) (Command, error) {
	words, err := Words(line)
	if err != nil {
		return Command{}, fmt.Errorf("%w in %q", err, line)
	}
	if len(words) < 2 {
		return Command{}, fmt.Errorf("%q is not a command: use set, delete or comment, and a path", line)
	}
	c := Command{Op: words[0], Path: words[1:]}
	switch c.Op {
	case "set", "delete":
	case "comment":
		if len(c.Path) < 2 {
			return Command{}, fmt.Errorf("%q needs a path and a text", line)
		}
		c.Value = c.Path[len(c.Path)-1]
		c.Path = c.Path[:len(c.Path)-1]
	default:
		return Command{}, fmt.Errorf("%q is not a command: it must start with set, delete or comment", line)
	}
	for i, w := range c.Path {
		// Only a value, which comes last, may have spaces. This keeps the path that is
		// checked the same as the path that VyOS changes.
		if w == "" || (i < len(c.Path)-1 && strings.ContainsFunc(w, unicode.IsSpace)) {
			return Command{}, fmt.Errorf("%q has an empty word, or spaces inside its path", line)
		}
	}
	return c, nil
}

// String returns the command as VyOS prints it, with the last word quoted.
func (c Command) String() string {
	words := slices.Clone(c.Path)
	if c.Op == "comment" {
		words = append(words, c.Value)
	}
	if n := len(words) - 1; n > 0 && c.Op != "delete" || n >= 0 && strings.ContainsFunc(words[n], unicode.IsSpace) {
		words[n] = "'" + words[n] + "'"
	}
	return c.Op + " " + strings.Join(words, " ")
}

// Words splits a line at its spaces, except inside quotes.
func Words(line string) ([]string, error) {
	var words []string
	var word strings.Builder
	var quote rune
	started := false
	for _, r := range line {
		switch {
		case unicode.IsControl(r) && r != '\t':
			return nil, errors.New("a line break or control character")
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(r)
		case r == '\'' || r == '"':
			quote, started = r, true
		case unicode.IsSpace(r):
			if started {
				words = append(words, word.String())
				word.Reset()
				started = false
			}
		default:
			word.WriteRune(r)
			started = true
		}
	}
	if quote != 0 {
		return nil, errors.New("a quote that isn't closed")
	}
	if started {
		words = append(words, word.String())
	}
	return words, nil
}

// CheckOperational refuses words that have no place in an operational command, so that
// nothing on the router can take them for more than a word.
func CheckOperational(path []string) error {
	for _, w := range path {
		if w == "" || strings.ContainsAny(w, "|&;<>()$`\\\"'*?[]#~!{}") || strings.ContainsFunc(w, func(r rune) bool {
			return unicode.IsSpace(r) || unicode.IsControl(r)
		}) {
			return fmt.Errorf("%q can't be part of a command", w)
		}
	}
	return nil
}

// protected are the parts of the configuration that decide who controls the router, or that
// run programs on it.
var protected = [][]string{
	{"container"},
	{"pki"},
	{"service", "https"},
	{"service", "ssh"},
	{"service", "event-handler"},
	{"system", "config-management"},
	{"system", "login"},
	{"system", "task-scheduler"},
}

// Protected returns the protected part of the configuration that a path belongs to or
// contains, or "".
func Protected(path []string) string {
	for _, p := range protected {
		n := min(len(p), len(path))
		if slices.Equal(p[:n], path[:n]) {
			return strings.Join(p, " ")
		}
	}
	// Scripts that VyOS runs, for example when a VRRP group changes.
	for _, w := range path {
		if strings.HasSuffix(w, "script") || w == "openvpn-option" {
			return w
		}
	}
	return ""
}
