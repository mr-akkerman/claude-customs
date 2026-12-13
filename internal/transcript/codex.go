package transcript

import (
	"encoding/json"
	"strings"
)

// ParseCodexLine converts one Codex rollout line (~/.codex/sessions/**/*.jsonl) into entries.
// Best effort: the Codex log format is not a public contract. See docs/audit.md#supported-sources.
func ParseCodexLine(line []byte) ([]Entry, error) {
	var l struct {
		Timestamp string          `json:"timestamp"`
		Type      string          `json:"type"`
		Payload   json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(line, &l); err != nil {
		return nil, err
	}
	base := Entry{Timestamp: l.Timestamp}
	var p map[string]any
	if json.Unmarshal(l.Payload, &p) != nil {
		return nil, nil
	}
	ptype, _ := p["type"].(string)
	var out []Entry
	switch l.Type {
	case "turn_context":
		if m, _ := p["model"].(string); m != "" {
			e := base
			e.Kind, e.Model = KindModel, m
			if eff, _ := p["effort"].(string); eff != "" {
				e.Effort = eff
			}
			out = append(out, e)
		}
	case "response_item":
		switch ptype {
		case "message":
			if role, _ := p["role"].(string); role == "user" {
				var b strings.Builder
				if arr, ok := p["content"].([]any); ok {
					for _, c := range arr {
						if m, ok := c.(map[string]any); ok {
							if t, _ := m["text"].(string); t != "" && !strings.HasPrefix(strings.TrimSpace(t), "<") {
								b.WriteString(t)
								b.WriteByte('\n')
							}
						}
					}
				}
				if t := strings.TrimSpace(b.String()); t != "" {
					e := base
					e.Kind, e.Text = KindUser, t
					out = append(out, e)
				}
			}
		case "function_call_output", "custom_tool_call_output":
			e := base
			e.Kind = KindToolResult
			e.ToolUseID, _ = p["call_id"].(string)
			switch o := p["output"].(type) {
			case string:
				e.Text = o
			default:
				e.Text = stringLeaves(o)
			}
			out = append(out, e)
		case "web_search_call":
			if a, ok := p["action"].(map[string]any); ok {
				if q, _ := a["query"].(string); q != "" {
					e := base
					e.Kind, e.Tool = KindToolUse, "WebSearch"
					e.ToolUseID, _ = p["id"].(string)
					e.Input = map[string]any{"query": q}
					out = append(out, e)
				}
			}
		}
	}
	return out, nil
}
