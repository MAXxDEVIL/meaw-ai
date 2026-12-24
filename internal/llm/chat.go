package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/MAXxDEVIL/meaw-ai/internal/auth"
	"github.com/MAXxDEVIL/meaw-ai/internal/config"
)

type Call struct {
	Index    int    `json:"index,omitempty"`
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}
type Message struct {
	InputTokens int               `json:"-"`
	Role        string            `json:"role"`
	Content     string            `json:"content"`
	Calls       []Call            `json:"tool_calls,omitempty"`
	CallID      string            `json:"tool_call_id,omitempty"`
	Parts       []json.RawMessage `json:"parts,omitempty"`
}

type Client struct {
	Profile config.Profile
}

var client = &http.Client{Timeout: 3 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (c Client) request(ctx context.Context, method, path string, data []byte) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.Profile.BaseURL+path, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	key, oauth, err := auth.Resolve(ctx, c.Profile)
	if err != nil {
		return nil, err
	}
	switch c.Profile.Provider {
	case "anthropic":
		req.Header.Set("anthropic-version", "2023-06-01")
		req.Header.Set("x-api-key", key)
	case "gemini":
		if oauth {
			req.Header.Set("Authorization", "Bearer "+key)
			req.Header.Set("x-goog-user-project", os.Getenv("MEAW_GOOGLE_PROJECT"))
		} else {
			req.Header.Set("x-goog-api-key", key)
		}
	default:
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("provider: HTTP %d (check profile, key and model)", resp.StatusCode)
	}
	return resp.Body, nil
}

func (c Client) ListModels(ctx context.Context) ([]string, error) {
	body, err := c.request(ctx, "GET", "/models", nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	var models struct{ Data []struct{ ID string } }
	if err := json.NewDecoder(io.LimitReader(body, 1<<20)).Decode(&models); err != nil {
		return nil, err
	}
	var ids []string
	for _, m := range models.Data {
		if m.ID != "" && strings.IndexFunc(m.ID, unicode.IsSpace) == -1 && strings.IndexFunc(m.ID, unicode.IsControl) == -1 {
			ids = append(ids, m.ID)
		}
	}
	if len(ids) == 0 {
		return nil, errors.New("no local model found; configure /model")
	}
	return ids, nil
}

func (c *Client) Stream(ctx context.Context, messages []Message, tools []any, emit func(string)) (Message, int, error) {
	if c.Profile.Provider == "anthropic" || c.Profile.Provider == "gemini" {
		return c.native(ctx, messages, tools, emit)
	}
	if c.Profile.Model == "" {
		ids, err := c.ListModels(ctx)
		if err != nil {
			return Message{}, 0, err
		}
		c.Profile.Model = ids[0]
	}
	data, err := json.Marshal(map[string]any{"model": c.Profile.Model, "messages": messages, "tools": tools, "stream": true, "stream_options": map[string]bool{"include_usage": true}})
	if err != nil {
		return Message{}, 0, err
	}
	body, err := c.request(ctx, "POST", "/chat/completions", data)
	if err != nil {
		return Message{}, 0, err
	}
	defer func() { _ = body.Close() }()
	return parse(body, emit)
}

func parse(r io.Reader, emit func(string)) (Message, int, error) {
	s := bufio.NewScanner(io.LimitReader(r, 16<<20))
	s.Buffer(nil, 1<<20)
	answer := Message{Role: "assistant"}
	tokens := 0
	finished := false
	for s.Scan() {
		payload, ok := strings.CutPrefix(s.Text(), "data:")
		if !ok {
			continue
		}
		payload = strings.TrimSpace(payload)
		if payload == "[DONE]" {
			break
		}
		var chunk struct {
			Error json.RawMessage
			Usage struct {
				Total int `json:"total_tokens"`
				Input int `json:"prompt_tokens"`
			}
			Choices []struct {
				Delta  Message
				Finish string `json:"finish_reason"`
			}
		}
		if json.Unmarshal([]byte(payload), &chunk) != nil || (chunk.Error != nil && string(chunk.Error) != "null") {
			return Message{}, 0, errors.New("invalid provider stream or API error")
		}
		tokens += chunk.Usage.Total
		if chunk.Usage.Input > 0 {
			answer.InputTokens = chunk.Usage.Input
		}
		for _, choice := range chunk.Choices {
			if finished {
				return Message{}, 0, errors.New("unexpected extra choice")
			}
			if text := choice.Delta.Content; text != "" {
				answer.Content += text
				emit(text)
			}
			for _, part := range choice.Delta.Calls {
				if part.Index < 0 || part.Index > len(answer.Calls) || part.Index >= 16 {
					return Message{}, 0, errors.New("invalid tool index")
				}
				if part.Index == len(answer.Calls) {
					answer.Calls = append(answer.Calls, Call{Type: "function"})
				}
				call := &answer.Calls[part.Index]
				call.ID += part.ID
				call.Function.Name += part.Function.Name
				call.Function.Arguments += part.Function.Arguments
			}
			switch choice.Finish {
			case "stop", "tool_calls":
				finished = true
			case "":
			default:
				return Message{}, 0, fmt.Errorf("generation stopped: %s", choice.Finish)
			}
		}
	}
	if err := s.Err(); err != nil {
		return Message{}, 0, err
	}
	if !finished || (answer.Content == "" && len(answer.Calls) == 0) {
		return Message{}, 0, io.ErrUnexpectedEOF
	}
	for _, call := range answer.Calls {
		if call.ID == "" || call.Function.Name == "" || !json.Valid([]byte(call.Function.Arguments)) {
			return Message{}, 0, errors.New("incomplete tool request")
		}
	}
	return answer, tokens, nil
}
