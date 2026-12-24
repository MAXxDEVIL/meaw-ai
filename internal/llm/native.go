package llm

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
)

type object = map[string]any

func (c Client) native(ctx context.Context, messages []Message, tools []any, emit func(string)) (Message, int, error) {
	gemini := c.Profile.Provider == "gemini"
	path := "/messages"
	var system string
	var turns []object
	var declarations []object
	for _, item := range tools {
		def, _ := item.(object)
		fn, _ := def["function"].(object)
		params, _ := fn["parameters"].(object)
		if params == nil {
			return Message{}, 0, errors.New("invalid tool schema")
		}
		decl := object{"name": fn["name"], "description": fn["description"]}
		if gemini {
			decl["parameters"] = object{"type": "object", "properties": params["properties"], "required": params["required"]}
		} else {
			decl["input_schema"] = params
		}
		declarations = append(declarations, decl)
	}
	names := map[string]string{}
	field := "content"
	if gemini {
		field = "parts"
	}
	for _, m := range messages {
		role := m.Role
		var parts []any
		switch role {
		case "system":
			system = m.Content
			continue
		case "tool":
			role = "user"
			if gemini {
				response := object{"name": names[m.CallID], "response": object{"result": m.Content}}
				if !strings.HasPrefix(m.CallID, "meaw-local-") {
					response["id"] = m.CallID
				}
				parts = append(parts, object{"functionResponse": response})
			} else {
				parts = append(parts, object{"type": "tool_result", "tool_use_id": m.CallID, "content": m.Content})
			}
		default:
			if gemini && role == "assistant" {
				role = "model"
			}
			if gemini && len(m.Parts) > 0 {
				for _, part := range m.Parts {
					parts = append(parts, part)
				}
			} else if m.Content != "" {
				block := object{"text": m.Content}
				if !gemini {
					block["type"] = "text"
				}
				parts = append(parts, block)
			}
			for _, call := range m.Calls {
				names[call.ID] = call.Function.Name
				if !gemini {
					parts = append(parts, object{"type": "tool_use", "id": call.ID, "name": call.Function.Name, "input": json.RawMessage(call.Function.Arguments)})
				} else if len(m.Parts) == 0 {
					parts = append(parts, object{"functionCall": object{"name": call.Function.Name, "args": json.RawMessage(call.Function.Arguments)}})
				}
			}
		}
		if n := len(turns); n > 0 && turns[n-1]["role"] == role {
			turns[n-1][field] = append(turns[n-1][field].([]any), parts...)
		} else {
			turns = append(turns, object{"role": role, field: parts})
		}
	}
	payload := object{"model": c.Profile.Model, "system": system, "messages": turns, "max_tokens": 8192, "stream": true, "tools": declarations}
	if gemini {
		path = "/models/" + url.PathEscape(c.Profile.Model) + ":streamGenerateContent?alt=sse"
		payload = object{"contents": turns, "tools": []object{{"functionDeclarations": declarations}}}
		if system != "" {
			payload["systemInstruction"] = object{"parts": []object{{"text": system}}}
		}
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return Message{}, 0, err
	}
	body, err := c.request(ctx, "POST", path, data)
	if err != nil {
		return Message{}, 0, err
	}
	defer func() { _ = body.Close() }()
	return parseNative(body, gemini, emit)
}

type nativeChunk struct {
	Type    string
	Error   json.RawMessage
	Message struct {
		Usage struct {
			Input int `json:"input_tokens"`
		}
	}
	Usage struct {
		Output int `json:"output_tokens"`
	}
	Block struct{ Type, Name, ID, Text string } `json:"content_block"`
	Delta struct {
		Type, Text string
		JSON       string `json:"partial_json"`
		Stop       string `json:"stop_reason"`
	}
	Candidates []struct {
		Content      struct{ Parts []json.RawMessage }
		FinishReason string
	}
	UsageMetadata struct{ TotalTokenCount, PromptTokenCount int }
}

func parseNative(r io.Reader, gemini bool, emit func(string)) (Message, int, error) {
	s := bufio.NewScanner(io.LimitReader(r, 16<<20))
	s.Buffer(nil, 1<<20)
	out := Message{Role: "assistant"}
	input, output := 0, 0
	finished := false
	var text strings.Builder
	addText := func(t string) {
		if t != "" {
			text.WriteString(t)
			emit(t)
		}
	}
	bad := errors.New("invalid or incomplete provider response")
	for s.Scan() {
		line, ok := strings.CutPrefix(s.Text(), "data:")
		if !ok {
			continue
		}
		var e nativeChunk
		if json.Unmarshal([]byte(line), &e) != nil || e.Type == "error" || len(e.Error) > 0 {
			return Message{}, 0, bad
		}
		if gemini {
			if e.UsageMetadata.PromptTokenCount > 0 {
				out.InputTokens = e.UsageMetadata.PromptTokenCount
			}
			if e.UsageMetadata.TotalTokenCount > 0 {
				output = e.UsageMetadata.TotalTokenCount
			}
			for _, candidate := range e.Candidates {
				if finished {
					return Message{}, 0, bad
				}
				for _, raw := range candidate.Content.Parts {
					var p struct {
						Text         string
						Thought      bool
						FunctionCall *struct {
							ID, Name string
							Args     json.RawMessage
						}
					}
					if json.Unmarshal(raw, &p) != nil {
						return Message{}, 0, bad
					}
					if p.Thought {
						continue
					}
					out.Parts = append(out.Parts, raw)
					addText(p.Text)
					if f := p.FunctionCall; f != nil {
						call := Call{Type: "function", ID: f.ID}
						if call.ID == "" {
							call.ID = fmt.Sprintf("meaw-local-%d", len(out.Calls))
						}
						call.Function.Name = f.Name
						call.Function.Arguments = string(f.Args)
						out.Calls = append(out.Calls, call)
					}
				}
				switch candidate.FinishReason {
				case "STOP":
					finished = true
				case "":
				default:
					return Message{}, 0, bad
				}
			}
			continue
		}
		switch e.Type {
		case "message_start":
			input = e.Message.Usage.Input
			out.InputTokens = input
		case "content_block_start":
			switch e.Block.Type {
			case "tool_use":
				call := Call{ID: e.Block.ID, Type: "function"}
				call.Function.Name = e.Block.Name
				out.Calls = append(out.Calls, call)
			case "text":
				addText(e.Block.Text)
			}
		case "content_block_delta":
			switch e.Delta.Type {
			case "text_delta":
				addText(e.Delta.Text)
			case "input_json_delta":
				if len(out.Calls) == 0 {
					return Message{}, 0, bad
				}
				out.Calls[len(out.Calls)-1].Function.Arguments += e.Delta.JSON
			}
		case "message_delta":
			if e.Delta.Stop != "tool_use" && e.Delta.Stop != "end_turn" && e.Delta.Stop != "stop_sequence" {
				return Message{}, 0, bad
			}
			output = e.Usage.Output
		case "message_stop":
			finished = true
		}
	}
	if err := s.Err(); err != nil {
		return Message{}, 0, err
	}
	out.Content = text.String()
	if !finished || len(out.Calls) > 16 || len(out.Calls) == 0 && out.Content == "" {
		return Message{}, 0, bad
	}
	for _, call := range out.Calls {
		if call.ID == "" || call.Function.Name == "" || !json.Valid([]byte(call.Function.Arguments)) {
			return Message{}, 0, bad
		}
	}
	return out, input + output, nil
}
