package agent

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const limit = 64 << 10

var errDenied = errors.New("denied")

func schema(name, description string, fields ...string) any {
	props := map[string]any{}
	for _, field := range fields {
		props[field] = map[string]string{"type": "string"}
	}
	return map[string]any{"type": "function", "function": map[string]any{
		"name": name, "description": description, "parameters": map[string]any{"type": "object", "properties": props, "required": fields, "additionalProperties": false},
	}}
}

var readSchemas = []any{
	schema("list_dir", "List directory entries. Use . for root.", "path"),
	schema("read_file", "Read a UTF-8 file up to 64 KiB.", "path"),
	schema("grep", "Search a file or directory recursively with a Go regex.", "path", "pattern"),
}
var planSchemas = append(slices.Clone(readSchemas), schema("todo", "Submit the implementation plan for approval. Put one task per line in tasks.", "tasks"))
var schemas = append(slices.Clone(readSchemas),
	schema("write_file", "Create or replace a complete text file.", "path", "content"),
	schema("edit_file", "Replace exactly one occurrence of old with new.", "path", "old", "new"),
	schema("run_shell", "Run a shell command with user approval.", "command"),
)
var approvedSchemas = append(slices.Clone(schemas), schema("complete", "Mark an approved task complete by its 1-based number as a string.", "number"))

func allowed(root *os.Root, path string) error {
	if !fs.ValidPath(path) || !filepath.IsLocal(path) || strings.Contains(path, `\`) {
		return errors.New("use a relative workspace path")
	}
	p := "."
	for _, part := range strings.Split(path, "/") {
		p = filepath.Join(p, part)
		lower := strings.ToLower(part)
		if lower == ".git" || lower == ".meaw" || lower == ".ssh" || strings.HasPrefix(lower, ".env") || strings.HasSuffix(lower, ".pem") || strings.HasSuffix(lower, ".key") {
			return errors.New("protected path")
		}
		info, err := root.Lstat(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return errors.New("links and special files are blocked")
		}
	}
	return nil
}

func read(root *os.Root, path string) (string, error) {
	f, err := root.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return "", err
	}
	if len(data) > limit || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return "", errors.New("binary or oversized file")
	}
	return string(data), nil
}

func (s *Session) execute(ctx context.Context, root *os.Root, name, args string, approve func(string) bool) (string, error) {
	var a map[string]string
	if json.Unmarshal([]byte(args), &a) != nil {
		return "", errors.New("invalid tool arguments")
	}
	if name == "run_shell" {
		if a["command"] == "" {
			return "", errors.New("missing command")
		}
		if !approve(fmt.Sprintf("Unsandboxed shell in %s\n%+q", root.Name(), a["command"])) {
			return "", errDenied
		}
		return shell(ctx, root.Name(), a["command"])
	}
	path := a["path"]
	if err := allowed(root, path); err != nil {
		return "", err
	}
	if _, err := root.Lstat(".git"); err == nil {
		ignored, err := ignoredPaths(ctx, root, []string{path})
		if err != nil {
			return "", err
		}
		if ignored[path] {
			return "", errors.New("path excluded by Git")
		}
	}
	switch name {
	case "read_file":
		return read(root, path)
	case "grep", "list_dir":
		return search(ctx, root, path, name, a["pattern"])
	case "write_file", "edit_file":
		before, err := read(root, path)
		create := errors.Is(err, os.ErrNotExist)
		if err != nil && (!create || name != "write_file") {
			return "", err
		}
		content, ok := a["content"]
		if name == "edit_file" {
			_, ok = a["new"]
			if a["old"] == "" || strings.Count(before, a["old"]) != 1 {
				return "", errors.New("old must match exactly once")
			}
			content = strings.Replace(before, a["old"], a["new"], 1)
		}
		if !ok || len(content) > limit || strings.ContainsRune(content, 0) {
			return "", errors.New("missing, binary or oversized content")
		}
		if !create && content == before {
			return "unchanged", nil
		}
		c := change{path, before, content, create}
		if !approve(c.diff()) {
			return "", errDenied
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if err := allowed(root, path); err != nil {
			return "", err
		}
		now, err := read(root, path)
		if create && !errors.Is(err, os.ErrNotExist) || !create && (err != nil || now != before) {
			return "", errors.New("file changed during review")
		}
		if err := s.apply(root, c); err != nil {
			return "", err
		}
		return "saved", nil
	default:
		return "", errors.New("unknown tool")
	}
}

func save(root *os.Root, path, content string, create bool) error {
	mode := fs.FileMode(0600)
	if !create {
		info, err := root.Stat(path)
		if err != nil {
			return err
		}
		mode = info.Mode().Perm()
	}
	tmp := filepath.Join(filepath.Dir(path), ".meaw-"+rand.Text())
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	defer func() { _ = root.Remove(tmp) }()
	_, err = f.WriteString(content)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if create {
		return root.Link(tmp, path)
	}
	return root.Rename(tmp, path)
}

func ignoredPaths(ctx context.Context, root *os.Root, paths []string) (map[string]bool, error) {
	cmd := exec.CommandContext(ctx, "git", "-c", "core.fsmonitor=false", "check-ignore", "--no-index", "-z", "--stdin")
	cmd.Dir = root.Name()
	cmd.Stdin = strings.NewReader(strings.Join(paths, "\x00") + "\x00")
	data, err := cmd.Output()
	if err != nil && cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 1 {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("checking Git exclusions: %w", err)
	}
	ignored := map[string]bool{}
	for p := range strings.SplitSeq(string(data), "\x00") {
		ignored[p] = true
	}
	return ignored, nil
}

type gitFiles struct {
	fs.FS
	ctx  context.Context
	root *os.Root
}

func (g gitFiles) ReadDir(dir string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(g.FS, dir)
	if err != nil || len(entries) == 0 {
		return entries, err
	}
	paths := make([]string, len(entries))
	for i, e := range entries {
		paths[i] = filepath.ToSlash(filepath.Join(dir, e.Name()))
	}
	ignored, err := ignoredPaths(g.ctx, g.root, paths)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(entries, func(e fs.DirEntry) bool { return ignored[filepath.ToSlash(filepath.Join(dir, e.Name()))] }), nil
}

func search(ctx context.Context, root *os.Root, path, name, pattern string) (string, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	count := 0
	files := root.FS()
	if _, err := root.Lstat(".git"); err == nil {
		files = gitFiles{files, ctx, root}
	}
	err = fs.WalkDir(files, path, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return err
		}
		if count >= 500 || out.Len() >= limit {
			return fs.SkipAll
		}
		if p != path && (allowed(root, p) != nil || d.Name() == "node_modules") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if name == "list_dir" {
			if p == path && d.IsDir() {
				return nil
			}
			fmt.Fprintln(&out, p)
			count++
			if d.IsDir() {
				return fs.SkipDir
			}
		} else if !d.IsDir() {
			data, err := read(root, p)
			if err != nil && path == p {
				return err
			}
			for i, line := range strings.Split(data, "\n") {
				if re.MatchString(line) {
					fmt.Fprintf(&out, "%s:%d:%s\n", p, i+1, line)
					count++
					if count >= 500 || out.Len() >= limit {
						return fs.SkipAll
					}
				}
			}
		}
		return nil
	})
	return capped(out.String()), err
}

func capped(s string) string {
	if len(s) > limit {
		return s[:limit] + "\n[truncated]"
	}
	return s
}

type output struct{ bytes.Buffer }

func (o *output) Write(b []byte) (int, error) {
	o.Buffer.Write(b[:min(len(b), limit+1-o.Len())])
	return len(b), nil
}

func shell(ctx context.Context, dir, command string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", command)
	configureShell(cmd)
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + os.Getenv("HOME"), "PATH=" + os.Getenv("PATH")}
	cmd.WaitDelay = time.Second
	var out output
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return capped(out.String()), err
}
