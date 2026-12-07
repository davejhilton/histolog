package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Config holds histolog's settings.
//
// Each setting is taken from the first of these that sets it:
//
//  1. a command-line flag (-dir only)
//  2. an environment variable (HISTOLOG_DIR only)
//  3. the config file, $XDG_CONFIG_HOME/histolog/config
//     (~/.config/histolog/config when XDG_CONFIG_HOME is unset)
//  4. the defaults below
//
// The config file has one "key = value" per line. Lines starting with #
// are comments. Keys:
//
//	dir    = folder for saved dumps. ~ is expanded.
//	keep   = how many dumps to keep. Older ones are deleted on save.
//	ignore = a regular expression (Go RE2 syntax) for a line that doesn't
//	         count. A dump where every line matches some ignore pattern
//	         isn't saved. Repeat the key to add patterns. An empty
//	         "ignore =" drops every pattern set before it, defaults included.
type Config struct {
	Dir    string
	Keep   int
	Ignore []*regexp.Regexp
}

var defaultIgnore = []string{
	`^[[:space:]]*$`, // blank lines
	`^Last login: `,  // macOS login banner
}

func defaultConfig() Config {
	home, _ := os.UserHomeDir()
	c := Config{
		Dir:  filepath.Join(home, ".local", "state", "histolog", "scrollback"),
		Keep: 50,
	}
	for _, p := range defaultIgnore {
		c.Ignore = append(c.Ignore, regexp.MustCompile(p))
	}
	return c
}

func configPath() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "histolog", "config")
}

// loadConfig applies the config file and environment over the defaults.
// A missing config file is fine.
func loadConfig() (Config, error) {
	c := defaultConfig()
	path := configPath()
	if f, err := os.Open(path); err == nil {
		defer f.Close()
		if err := c.parse(f, path); err != nil {
			return c, err
		}
	} else if !os.IsNotExist(err) {
		return c, err
	}
	if d := os.Getenv("HISTOLOG_DIR"); d != "" {
		c.Dir = expandHome(d)
	}
	return c, nil
}

func (c *Config) parse(f *os.File, path string) error {
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			return fmt.Errorf("%s:%d: expected key = value", path, n)
		}
		key, val = strings.TrimSpace(key), strings.TrimSpace(val)
		switch key {
		case "dir":
			c.Dir = expandHome(val)
		case "keep":
			k, err := strconv.Atoi(val)
			if err != nil || k < 1 {
				return fmt.Errorf("%s:%d: keep must be a whole number of at least 1", path, n)
			}
			c.Keep = k
		case "ignore":
			if val == "" {
				c.Ignore = nil
				continue
			}
			re, err := regexp.Compile(val)
			if err != nil {
				return fmt.Errorf("%s:%d: bad ignore pattern: %v", path, n, err)
			}
			c.Ignore = append(c.Ignore, re)
		default:
			return fmt.Errorf("%s:%d: unknown key %q", path, n, key)
		}
	}
	return sc.Err()
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, p[1:])
	}
	return p
}
