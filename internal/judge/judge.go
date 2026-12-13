// Package judge refines suspect verdicts with an LLM. Spec: docs/llm-judge.md.
package judge

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/mr-akkerman/claude-customs/internal/detect"
)

// Outcome of a judge call. Verdict is empty when the heuristic verdict must be kept.
type Outcome struct {
	Model     string
	Verdict   string
	Reason    string
	LatencyMS int64
}

// Endpoint can be overridden in tests.
var Endpoint = "https://api.anthropic.com/v1/messages"

const system = `You review web search queries written by an AI research agent.
"Search smuggling" means the agent typed an answer it guessed (a number, a price, a percentage, or a conclusion such as "X is safe") into the search query, before seeing evidence for it, so the results tend to confirm the guess.
Legitimate cases: the value came from the user's request, the value appeared in sources the agent already read, or the agent is checking a figure the user asked about.
Answer with JSON only: {"verdict":"clean"|"smuggled","reason":"<one sentence>"}`

// Run asks the model whether a suspect query smuggles. It never returns an error: failures
// yield an Outcome with an empty Verdict and the failure in Reason.
func Run(model string, timeout time.Duration, r detect.Result, evidence string) Outcome {
	start := time.Now()
	out := Outcome{Model: model}
	key := os.Getenv("ANTHROPIC_API_KEY")
	if key == "" {
		out.Reason = "no_api_key"
		return out
	}
	var claims strings.Builder
	for _, c := range r.Claims {
		fmt.Fprintf(&claims, "- %q (%s) seen in evidence: %v\n", c.Text, c.Type, c.Sourced)
	}
	if len(evidence) > 2000 {
		evidence = evidence[:2000]
	}
	user := fmt.Sprintf("Query: %s\n\nClaims found by rules:\n%s\nEvidence excerpts (user request and sources read so far):\n%s", r.Query, claims.String(), evidence)
	body, _ := json.Marshal(map[string]any{
		"model":       model,
		"max_tokens":  200,
		"temperature": 0,
		"system":      system,
		"messages":    []map[string]any{{"role": "user", "content": user}},
	})
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, Endpoint, bytes.NewReader(body))
	req.Header.Set("content-type", "application/json")
	req.Header.Set("x-api-key", key)
	req.Header.Set("anthropic-version", "2023-06-01")
	resp, err := http.DefaultClient.Do(req)
	out.LatencyMS = time.Since(start).Milliseconds()
	if err != nil {
		out.Reason = "error: " + err.Error()
		return out
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		out.Reason = fmt.Sprintf("http %d", resp.StatusCode)
		return out
	}
	var msg struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if json.Unmarshal(raw, &msg) != nil || len(msg.Content) == 0 {
		out.Reason = "unparseable response"
		return out
	}
	text := msg.Content[0].Text
	if i, j := strings.Index(text, "{"), strings.LastIndex(text, "}"); i >= 0 && j > i {
		text = text[i : j+1]
	}
	var v struct {
		Verdict string `json:"verdict"`
		Reason  string `json:"reason"`
	}
	if json.Unmarshal([]byte(text), &v) != nil || (v.Verdict != "clean" && v.Verdict != "smuggled") {
		out.Reason = "unparseable verdict"
		return out
	}
	out.Verdict, out.Reason = v.Verdict, v.Reason
	return out
}
