package agent

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/MAXxDEVIL/meaw-ai/internal/llm"
)

func TestGitExclusions(t *testing.T) {
	s := &Session{dir: t.TempDir()}
	dir := t.TempDir()
	if err := exec.Command("git", "init", "-q", dir).Run(); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	for path, text := range map[string]string{".gitignore": "private\n", "private": "secret", "public": "hello"} {
		if err := root.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	result, err := s.execute(t.Context(), root, "list_dir", `{"path":"."}`, nil)
	if err != nil || strings.Contains(result, "private") || !strings.Contains(result, "public") {
		t.Fatal(result, err)
	}
	if _, err := s.execute(t.Context(), root, "read_file", `{"path":"private"}`, nil); err == nil {
		t.Fatal("read ignored file")
	}
}

type fake struct{ t *testing.T }

func (f fake) Stream(_ context.Context, messages []llm.Message, tools []any, emit func(string)) (llm.Message, int, error) {
	if len(tools) != 6 {
		f.t.Fatal("missing tools")
	}
	if len(messages) == 2 {
		call := llm.Call{ID: "1", Type: "function"}
		call.Function.Name = "write_file"
		call.Function.Arguments = `{"path":"demo","content":"hi"}`
		return llm.Message{Role: "assistant", Calls: []llm.Call{call}}, 4, nil
	}
	last := messages[len(messages)-1]
	if last.Role != "tool" || last.CallID != "1" || last.Content != "saved" {
		f.t.Fatalf("unexpected result: %+v", last)
	}
	emit("done")
	return llm.Message{Role: "assistant", Content: "done"}, 3, nil
}

func TestApproval(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, yes := range []bool{false, true} {
		events := make(chan Event)
		s := &Session{dir: t.TempDir()}
		go s.Run(t.Context(), fake{t}, nil, "write demo", false, events)
		var asked, finished bool
		var tokens int
		var phases []Activity
		for e := range events {
			if e.Activity != 0 {
				phases = append(phases, e.Activity)
			}
			if e.Approval != nil {
				if _, err := os.Stat("demo"); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("premature write")
				}
				asked = strings.Contains(e.Text, "hi")
				e.Approval <- yes
			}
			tokens += e.Tokens
			if e.History != nil {
				finished = true
			}
		}
		want := []Activity{Thinking, Working}
		if yes {
			want = append(want, Thinking, Writing, Finished)
		}
		if !slices.Equal(phases, want) {
			t.Fatal(phases)
		}
		data, err := os.ReadFile("demo")
		if !asked || finished != yes || (yes && (string(data) != "hi" || tokens != 7)) || (!yes && !errors.Is(err, os.ErrNotExist)) {
			t.Fatal("bad approval state")
		}
	}
}

func TestShell(t *testing.T) {
	result, err := shell(t.Context(), t.TempDir(), "echo meaw")
	if err != nil || strings.TrimSpace(result) != "meaw" {
		t.Fatal(result, err)
	}
}

func TestTools(t *testing.T) {
	s := &Session{dir: t.TempDir()}
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if err := root.Symlink("../outside", "link"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"../escape", "/etc/passwd", "link", ".env", ".git/config"} {
		if allowed(root, path) == nil {
			t.Fatal(path)
		}
	}
	if err := root.WriteFile("a", []byte("foo foo"), 0600); err != nil {
		t.Fatal(err)
	}
	yes := func(string) bool { return true }
	if _, err := s.execute(t.Context(), root, "edit_file", `{"path":"a","old":"foo","new":"bar"}`, yes); err == nil {
		t.Fatal("ambiguous edit")
	}
	if _, err := s.execute(t.Context(), root, "edit_file", `{"path":"a","old":"foo foo","new":"bar"}`, yes); err != nil {
		t.Fatal(err)
	}
	if s, err := s.execute(t.Context(), root, "grep", `{"path":".","pattern":"bar"}`, yes); err != nil || s != "a:1:bar\n" {
		t.Fatal(s, err)
	}
	if _, err := s.execute(t.Context(), root, "run_shell", `{"command":"touch bad"}`, func(string) bool { return false }); !errors.Is(err, errDenied) {
		t.Fatal(err)
	}
	if _, err := root.Stat("bad"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("denied shell ran")
	}
}
