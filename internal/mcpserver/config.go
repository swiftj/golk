// Package mcpserver is lk-mcp: an MCP server that reads and edits a
// LegendKeeper wiki through the lk SDK, with a spoiler guard on every write.
package mcpserver

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"
)

// DefaultProject is the name of the project whose key is
// LEGENDKEEPER_API_KEY.
const DefaultProject = "default"

// Config is lk-mcp's configuration. It is read from the environment only.
type Config struct {
	// keys maps a project name to its API key. It is unexported so a key
	// can't be printed with the config.
	keys map[string]string
	// BaseURL overrides the API host; empty uses production.
	BaseURL string
	// ReadOnly registers only the read tools.
	ReadOnly bool
	// GuardFile is the spoiler guard's terms file.
	GuardFile string
	// GuardOff disables the guard. Without it and without GuardFile, writes
	// are refused.
	GuardOff bool
	LogLevel slog.Level
}

// ConfigFromEnv reads the configuration from environ (os.Environ form):
//
//	LEGENDKEEPER_API_KEY         key of the project named "default"
//	LEGENDKEEPER_API_KEY_<NAME>  key of the project named <name> (lower case)
//	LK_MCP_PROJECT_<N>_KEY       key of one more project, for a launcher with fixed variable names
//	LK_MCP_PROJECT_<N>_NAME      its name; without one it is project_<n>
//	LEGENDKEEPER_BASE_URL        API host
//	LK_MCP_READ_ONLY=true        read tools only
//	LK_MCP_GUARD_FILE            spoiler guard terms file
//	LK_MCP_GUARD=off             run without a spoiler guard (false too; on and true are the default)
//	LK_MCP_LOG_LEVEL             debug, info (default), warn or error
func ConfigFromEnv(environ []string) (Config, error) {
	c := Config{keys: map[string]string{}, LogLevel: slog.LevelInfo}
	slots := map[string]*projectSlot{}
	for _, kv := range environ {
		k, v, _ := strings.Cut(kv, "=")
		switch {
		case k == "LEGENDKEEPER_API_KEY":
			if v != "" {
				c.keys[DefaultProject] = v
			}
		case strings.HasPrefix(k, "LEGENDKEEPER_API_KEY_"):
			name := strings.ToLower(strings.TrimPrefix(k, "LEGENDKEEPER_API_KEY_"))
			if v == "" {
				continue
			}
			if name == "" || name == DefaultProject || !validName(name) {
				return Config{}, fmt.Errorf("lk-mcp: %s: project names are letters, digits and _, and %q is reserved", k, DefaultProject)
			}
			c.keys[name] = v
		case strings.HasPrefix(k, slotPrefix):
			n, field, ok := cutLast(strings.TrimPrefix(k, slotPrefix), "_")
			if !ok || n == "" || field != "KEY" && field != "NAME" {
				continue
			}
			s := slots[n]
			if s == nil {
				s = &projectSlot{}
				slots[n] = s
			}
			if field == "KEY" {
				s.key = v
			} else {
				s.name = v
			}
		case k == "LEGENDKEEPER_BASE_URL":
			c.BaseURL = v
		case k == "LK_MCP_READ_ONLY":
			b, err := parseBool(k, v)
			if err != nil {
				return Config{}, err
			}
			c.ReadOnly = b
		case k == "LK_MCP_GUARD_FILE":
			c.GuardFile = v
		case k == "LK_MCP_GUARD":
			switch strings.ToLower(v) {
			// true and false come from a boolean setting of the Claude
			// Desktop extension (plugin/mcpb/manifest.json).
			case "off", "false":
				c.GuardOff = true
			case "", "on", "true":
			default:
				return Config{}, fmt.Errorf("lk-mcp: LK_MCP_GUARD must be on or off (or true or false), not %q", v)
			}
		case k == "LK_MCP_LOG_LEVEL":
			if v != "" {
				if err := c.LogLevel.UnmarshalText([]byte(v)); err != nil {
					return Config{}, fmt.Errorf("lk-mcp: LK_MCP_LOG_LEVEL: %w", err)
				}
			}
		}
	}
	if err := c.addSlots(slots); err != nil {
		return Config{}, err
	}
	return c, nil
}

// slotPrefix starts the variables of a numbered project slot. The Claude
// Desktop extension uses them: its manifest has a fixed set of variables,
// so it can't put a project's name in a variable's name (D-029).
const slotPrefix = "LK_MCP_PROJECT_"

type projectSlot struct{ name, key string }

// addSlots adds the numbered project slots to c. A slot without a key is
// ignored. A name is made lower case, with each space or hyphen an
// underscore, so "Druskenvald SPG" is druskenvald_spg.
func (c *Config) addSlots(slots map[string]*projectSlot) error {
	ns := make([]string, 0, len(slots))
	for n := range slots {
		ns = append(ns, n)
	}
	slices.Sort(ns)
	for _, n := range ns {
		s := slots[n]
		if s.key == "" {
			continue
		}
		v := slotPrefix + n + "_NAME"
		name := strings.NewReplacer(" ", "_", "-", "_").Replace(strings.ToLower(strings.TrimSpace(s.name)))
		if name == "" {
			name = "project_" + strings.ToLower(n)
		}
		if name == DefaultProject || !validName(name) {
			return fmt.Errorf("lk-mcp: %s: project names are letters, digits, spaces, - and _, and %q is reserved", v, DefaultProject)
		}
		if _, dup := c.keys[name]; dup {
			return fmt.Errorf("lk-mcp: %s: two projects are named %q; give each its own name", v, name)
		}
		c.keys[name] = s.key
	}
	return nil
}

// cutLast cuts s around the last sep.
func cutLast(s, sep string) (before, after string, found bool) {
	i := strings.LastIndex(s, sep)
	if i < 0 {
		return s, "", false
	}
	return s[:i], s[i+len(sep):], true
}

// WithKey returns c with name's key set. It is for tests and embedders.
func (c Config) WithKey(name, key string) Config {
	keys := map[string]string{name: key}
	for k, v := range c.keys {
		if k != name {
			keys[k] = v
		}
	}
	c.keys = keys
	return c
}

// Projects returns the configured project names, sorted.
func (c Config) Projects() []string {
	names := make([]string, 0, len(c.keys))
	for n := range c.keys {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

// String describes c without its keys.
func (c Config) String() string {
	guard := "off"
	if !c.GuardOff {
		guard = "file"
		if c.GuardFile == "" {
			guard = "unset (writes refused)"
		}
	}
	return fmt.Sprintf("lk-mcp config: projects %v, read-only %t, guard %s", c.Projects(), c.ReadOnly, guard)
}

// GoString describes c for %#v, also without its keys.
func (c Config) GoString() string { return c.String() }

func validName(s string) bool {
	for _, r := range s {
		if r != '_' && (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

func parseBool(k, v string) (bool, error) {
	switch strings.ToLower(v) {
	case "", "false", "0", "no":
		return false, nil
	case "true", "1", "yes":
		return true, nil
	}
	return false, fmt.Errorf("lk-mcp: %s must be true or false, not %q", k, v)
}
