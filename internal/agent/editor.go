package agent

import (
	"errors"
	"os"
	"strings"
	"unicode/utf8"
)

func OpenText(path string) (string, error) {
	root, err := os.OpenRoot(".")
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	if err := allowed(root, path); err != nil {
		return "", err
	}
	return read(root, path)
}

// SaveText records manual edits in the same undo stack as reviewed edits.
func (s *Session) SaveText(path, before, after string) error {
	if len(after) > limit || !utf8.ValidString(after) || strings.ContainsRune(after, 0) {
		return errors.New("expected UTF-8 text up to 64 KiB")
	}
	root, err := os.OpenRoot(".")
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if err := allowed(root, path); err != nil {
		return err
	}
	now, err := read(root, path)
	if err != nil {
		return err
	}
	if now != before {
		return errors.New("file changed on disk; save refused")
	}
	if before == after {
		return nil
	}
	return s.apply(root, change{Path: path, Before: before, After: after})
}
