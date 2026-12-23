package agent

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/aymanbagabas/go-udiff"
)

// One run at a time owns the session. The UI can undo only between runs.
type Session struct {
	dir     string
	changes []change
	grants  map[string]bool
}

// Bind consent to one command in one working directory. Never store command text.
func grantPath(command string) (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	id := sha256.Sum256([]byte(cwd + "\x00" + command))
	return filepath.Join(home, ".meaw", "permissions", fmt.Sprintf("%x", id)), nil
}

func (s *Session) granted(command string) bool {
	path, err := grantPath(command)
	if err != nil {
		return false
	}
	if s.grants[path] {
		return true
	}
	info, err := os.Lstat(path)
	// Windows uses the profile directory's inherited ACL, not Unix permission bits.
	return err == nil && info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode().Perm() == 0600) && info.Size() == 0
}

func (s *Session) Remember(command string, persistent bool) error {
	path, err := grantPath(command)
	if err != nil {
		return err
	}
	if !persistent {
		if s.grants == nil {
			s.grants = map[string]bool{}
		}
		s.grants[path] = true
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	return f.Close()
}

type change struct {
	Path, Before, After string
	Created             bool
}

func (c change) diff() string {
	old := strconv.Quote(c.Path)
	if c.Created {
		old = "/dev/null"
		if c.After == "" {
			return "Create empty file " + strconv.Quote(c.Path)
		}
	}
	// Quote each line so terminal controls and invisible changes remain visible.
	visible := func(text string) string {
		var out strings.Builder
		for line := range strings.SplitAfterSeq(text, "\n") {
			if line == "" {
				continue
			}
			out.WriteString(strconv.Quote(line))
			out.WriteByte('\n')
		}
		return out.String()
	}
	return udiff.Unified(old, strconv.Quote(c.Path), visible(c.Before), visible(c.After))
}

func (s *Session) apply(root *os.Root, c change) error {
	if s.dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		s.dir = filepath.Join(home, ".meaw", "sessions", rand.Text())
	}
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	path := filepath.Join(s.dir, rand.Text()+".json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("snapshot: %w", err)
	}
	if err := save(root, c.Path, c.After, c.Created); err != nil {
		_ = os.Remove(path)
		return err
	}
	s.changes = append(s.changes, c)
	return nil
}

func (s *Session) Undo() (string, error) {
	if len(s.changes) == 0 {
		return "", errors.New("nothing to undo")
	}
	c := s.changes[len(s.changes)-1]
	root, err := os.OpenRoot(".")
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	if err := allowed(root, c.Path); err != nil {
		return "", err
	}
	now, err := read(root, c.Path)
	if err != nil {
		return "", err
	}
	if now != c.After {
		return "", fmt.Errorf("%q changed after the edit; undo refused", c.Path)
	}
	if c.Created {
		err = root.Remove(c.Path)
	} else {
		err = save(root, c.Path, c.Before, false)
	}
	if err != nil {
		return "", err
	}
	s.changes = s.changes[:len(s.changes)-1]
	return c.Path, nil
}
