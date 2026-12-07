package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"
)

func TestOnlyNoise(t *testing.T) {
	ign := defaultConfig().Ignore
	ign = append(ign, regexp.MustCompile(`^➜ [^ ]+ [^ ]+\$[[:space:]]*$`))
	cases := map[string]bool{
		"":     true,
		"\n\n": true,
		"➜ mac:foo daveh$ \n\nLast login: Mon Dec  7 09:34:05 on ttys014\n➜ mac:foo daveh$\n": true,
		"➜ mac:foo daveh$ ls\na b\n": false,
		"hello\n":                    false,
	}
	for in, want := range cases {
		if got := onlyNoise([]byte(in), ign); got != want {
			t.Errorf("onlyNoise(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestWriteAndPrune(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 12, 7, 10, 0, 0, 0, time.Local)
	for i := range 5 {
		if _, err := writeDump(dir, "clear", []byte("x"), base.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(dir, "notes.md"), []byte("keep me"), 0o600)
	if err := prune(dir, 3); err != nil {
		t.Fatal(err)
	}
	m, _ := filepath.Glob(filepath.Join(dir, "*.txt"))
	if len(m) != 3 {
		t.Fatalf("got %d dumps, want 3: %v", len(m), m)
	}
	for _, p := range m {
		if filepath.Base(p) < "20261207-100002" {
			t.Errorf("kept an old dump: %s", p)
		}
		when, tag := parseName(filepath.Base(p), time.Time{})
		if tag != "clear" || when.Before(base) {
			t.Errorf("parseName(%s) = %v, %q", p, when, tag)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.md")); err != nil {
		t.Error("prune removed a non-dump file")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".saving-*")); len(left) > 0 {
		t.Errorf("temp files left: %v", left)
	}
}

func TestConfig(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("HISTOLOG_DIR", "")
	os.MkdirAll(filepath.Join(xdg, "histolog"), 0o700)
	write := func(s string) { os.WriteFile(filepath.Join(xdg, "histolog", "config"), []byte(s), 0o600) }

	write("# comment\ndir = ~/dumps\nkeep = 7\nignore = ^foo$\n")
	c, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	if c.Dir != filepath.Join(home, "dumps") || c.Keep != 7 || len(c.Ignore) != 3 {
		t.Errorf("got %+v", c)
	}

	t.Setenv("HISTOLOG_DIR", "/env/dir")
	c, _ = loadConfig()
	if c.Dir != "/env/dir" {
		t.Errorf("env should win over file, got %s", c.Dir)
	}

	write("ignore =\nignore = ^x$\n")
	c, _ = loadConfig()
	if len(c.Ignore) != 1 {
		t.Errorf("empty ignore should reset, got %d", len(c.Ignore))
	}

	for _, bad := range []string{"keep = 0\n", "ignore = (\n", "nope = 1\n", "justtext\n"} {
		write(bad)
		if _, err := loadConfig(); err == nil {
			t.Errorf("expected error for %q", bad)
		}
	}
}
