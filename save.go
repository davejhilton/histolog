package main

import (
	"bufio"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// runSave copies a dump Ghostty wrote into the dump folder, unless it's
// only noise, then deletes all but the newest dumps.
func runSave(args []string) error {
	fs := flag.NewFlagSet("histolog save", flag.ContinueOnError)
	tag := fs.String("tag", "clear", "label stored in the file name, such as clear or close")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: histolog save [-tag TAG] FILE")
	}
	if strings.ContainsAny(*tag, "-/ ") || *tag == "" {
		return errors.New("tag can't be empty or contain '-', '/' or spaces")
	}

	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	if onlyNoise(data, cfg.Ignore) {
		return nil
	}
	if err := os.MkdirAll(cfg.Dir, 0o700); err != nil {
		return err
	}
	if _, err := writeDump(cfg.Dir, *tag, data, time.Now()); err != nil {
		return err
	}
	return prune(cfg.Dir, cfg.Keep)
}

// onlyNoise reports whether every line matches at least one ignore pattern.
func onlyNoise(data []byte, ignore []*regexp.Regexp) bool {
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
lines:
	for sc.Scan() {
		line := sc.Text()
		for _, re := range ignore {
			if re.MatchString(line) {
				continue lines
			}
		}
		return false
	}
	return true
}

// writeDump writes data to DIR/YYYYMMDD-HHMMSS-TAG-NNNNN.txt. It writes to
// a temp file first and renames it, so the browser never sees half a dump.
func writeDump(dir, tag string, data []byte, now time.Time) (string, error) {
	for range 10 {
		name := fmt.Sprintf("%s-%s-%05d.txt", now.Format("20060102-150405"), tag, rand.IntN(100000))
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			continue
		}
		tmp, err := os.CreateTemp(dir, ".saving-*")
		if err != nil {
			return "", err
		}
		_, werr := tmp.Write(data)
		cerr := tmp.Close()
		if err := errors.Join(werr, cerr); err != nil {
			os.Remove(tmp.Name())
			return "", err
		}
		if err := os.Rename(tmp.Name(), path); err != nil {
			os.Remove(tmp.Name())
			return "", err
		}
		return path, nil
	}
	return "", errors.New("couldn't pick an unused file name")
}

// prune deletes all but the newest keep dumps. File names start with a
// timestamp, so name order is time order.
func prune(dir string, keep int) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".txt") {
			names = append(names, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	var errs []error
	for _, n := range names[min(keep, len(names)):] {
		errs = append(errs, os.Remove(filepath.Join(dir, n)))
	}
	return errors.Join(errs...)
}
