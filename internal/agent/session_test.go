package agent

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/MAXxDEVIL/meaw-ai/internal/llm"
)

type script []llm.Call

func (calls script) Stream(_ context.Context, history []llm.Message, _ []any, _ func(string)) (llm.Message, int, error) {
	i := (len(history) - 2) / 2
	if i >= len(calls) {
		return llm.Message{Role: "assistant", Content: "finished"}, 0, nil
	}
	if i == 1 && !strings.Contains(history[len(history)-1].Content, "corrected task") {
		return llm.Message{}, 0, errors.New("edited plan missing")
	}
	return llm.Message{Role: "assistant", Calls: calls[i : i+1]}, 0, nil
}

func request(name, args string) llm.Call {
	c := llm.Call{ID: name, Type: "function"}
	c.Function.Name = name
	c.Function.Arguments = args
	return c
}

func TestPlanGatesAndUndo(t *testing.T) {
	t.Chdir(t.TempDir())
	const original = "before\r\nsecond line"
	if err := os.WriteFile("demo", []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	plan := request("todo", `{"tasks":"fix demo"}`)
	write := request("write_file", `{"path":"demo","content":"after\n"}`)
	for _, tc := range []struct {
		name                 string
		calls                script
		allowPlan, allowDiff bool
		want                 string
	}{
		{"blocked write", script{write}, false, false, ""},
		{"blocked shell", script{request("run_shell", `{"command":"touch bad"}`)}, false, false, ""},
		{"deny plan", script{plan, write}, false, false, "P"},
		{"deny diff", script{plan, write}, true, false, "PD"},
		{"approve", script{plan, write, request("complete", `{"number":"1"}`)}, true, true, "PDC"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &Session{dir: t.TempDir()}
			events := make(chan Event)
			go s.Run(t.Context(), tc.calls, nil, "fix demo", true, events)
			var got string
			for e := range events {
				switch {
				case e.Plan != nil:
					got += "P"
					if tc.allowPlan {
						e.Plan <- []string{"corrected task"}
					} else {
						e.Plan <- nil
					}
				case e.Approval != nil:
					got += "D"
					if !e.Diff || !strings.Contains(e.Text, `-"before\r\n"`) || !strings.Contains(e.Text, `+"after\n"`) {
						t.Errorf("unexpected diff %s", e.Text)
					}
					e.Approval <- tc.allowDiff
				case e.Completed == 1:
					got += "C"
				}
			}
			if got != tc.want {
				t.Fatalf("events %q want %q", got, tc.want)
			}
			if tc.allowDiff {
				if b, err := os.ReadFile("demo"); err != nil || string(b) != "after\n" {
					t.Fatal(string(b), err)
				}
				if _, err := s.Undo(); err != nil {
					t.Fatal(err)
				}
			}
			if b, err := os.ReadFile("demo"); err != nil || string(b) != original {
				t.Fatal(string(b), err)
			}
			if _, err := os.Stat("bad"); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("shell ran")
			}
		})
	}
}

func TestUndoNewFile(t *testing.T) {
	t.Chdir(t.TempDir())
	root, err := os.OpenRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	s := &Session{dir: t.TempDir()}
	if err := s.apply(root, change{Path: "new", Created: true, After: "agent"}); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile("new", []byte("manual"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Undo(); err == nil {
		t.Fatal("undo accepted concurrent edit")
	}
	if b, err := root.ReadFile("new"); err != nil || string(b) != "manual" {
		t.Fatal(string(b), err)
	}
	if err := root.WriteFile("new", []byte("agent"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	if _, err := root.Stat("new"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("created file remains")
	}
}

func TestCommandPermissions(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Chdir(t.TempDir())
	s := &Session{}
	if err := s.Remember("go test", false); err != nil {
		t.Fatal(err)
	}
	if !s.granted("go test") || s.granted("go test ./...") || new(Session).granted("go test") {
		t.Fatal("session scope")
	}
	if err := s.Remember("go test", true); err != nil {
		t.Fatal(err)
	}
	if !new(Session).granted("go test") {
		t.Fatal("persistent scope")
	}
	t.Chdir(t.TempDir())
	if s.granted("go test") {
		t.Fatal("permission crossed workspace boundary")
	}
}
