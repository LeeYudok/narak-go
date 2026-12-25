// Package rewrite asks an OpenAI-compatible chat endpoint (llmgw, vLLM,
// SGLang, Ollama /v1) to restructure a Markdown document before nk writes it
// to a target format. The model only ever returns Markdown; nk's codecs write
// the target format, so the output stays valid and deterministic for a given
// Markdown text.
package rewrite

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

//go:embed prompts/*.md
var prompts embed.FS

// Config selects the endpoint and model.
type Config struct {
	URL     string        // base URL ending in /v1, or a full .../chat/completions URL
	Model   string        // model or route name
	APIKey  string        // sent as a Bearer token when not empty
	Timeout time.Duration // whole request; 0 means 5 minutes
}

// ErrEmpty is returned when the model answers with no Markdown.
var ErrEmpty = errors.New("rewrite: model returned no content")

// Profiles lists the built-in instruction names in order.
func Profiles() []string {
	entries, err := prompts.ReadDir("prompts")
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		names = append(names, strings.TrimSuffix(e.Name(), ".md"))
	}
	sort.Strings(names)
	return names
}

// Instruction returns the instruction text for a built-in profile name, or
// the content of promptFile when it is set.
func Instruction(profile, promptFile string) (string, error) {
	if promptFile != "" {
		b, err := os.ReadFile(promptFile)
		if err != nil {
			return "", fmt.Errorf("rewrite: read prompt: %w", err)
		}
		if strings.TrimSpace(string(b)) == "" {
			return "", fmt.Errorf("rewrite: prompt file %s is empty", promptFile)
		}
		return string(b), nil
	}
	b, err := prompts.ReadFile("prompts/" + profile + ".md")
	if err != nil {
		return "", fmt.Errorf("rewrite: unknown profile %q (have %s)", profile, strings.Join(Profiles(), ", "))
	}
	return string(b), nil
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
	Stream      bool          `json:"stream"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// Rewrite sends md with instruction to the model and returns the Markdown it
// answers, with any <think> block and wrapping code fence removed. It asks
// for temperature 0; how repeatable the answer is still depends on the model.
func Rewrite(cfg Config, instruction, md string) (string, error) {
	if cfg.URL == "" || cfg.Model == "" {
		return "", errors.New("rewrite: -llm-url and -llm-model are required")
	}
	endpoint := strings.TrimRight(cfg.URL, "/")
	if !strings.HasSuffix(endpoint, "/chat/completions") {
		endpoint += "/chat/completions"
	}
	body, err := json.Marshal(chatRequest{
		Model: cfg.Model,
		Messages: []chatMessage{
			{Role: "system", Content: instruction},
			{Role: "user", Content: md},
		},
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	resp, err := (&http.Client{Timeout: timeout}).Do(req)
	if err != nil {
		return "", fmt.Errorf("rewrite: %w", err)
	}
	defer resp.Body.Close()
	rb, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return "", fmt.Errorf("rewrite: read response: %w", err)
	}
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("rewrite: status %d: %s", resp.StatusCode, snippet(rb))
	}
	var out chatResponse
	if err := json.Unmarshal(rb, &out); err != nil {
		return "", fmt.Errorf("rewrite: decode response: %w", err)
	}
	if len(out.Choices) == 0 {
		return "", ErrEmpty
	}
	text := CleanAnswer(out.Choices[0].Message.Content)
	if text == "" {
		return "", ErrEmpty
	}
	return text, nil
}

// CleanAnswer drops a leading <think>...</think> block and a code fence that
// wraps the whole answer, and trims surrounding blank lines.
func CleanAnswer(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "<think>") {
		if i := strings.Index(s, "</think>"); i >= 0 {
			s = strings.TrimSpace(s[i+len("</think>"):])
		}
	}
	lines := strings.Split(s, "\n")
	if len(lines) >= 2 {
		first := strings.TrimSpace(lines[0])
		last := strings.TrimSpace(lines[len(lines)-1])
		if strings.HasPrefix(first, "```") && last == "```" &&
			(first == "```" || first == "```markdown" || first == "```md") {
			s = strings.TrimSpace(strings.Join(lines[1:len(lines)-1], "\n"))
		}
	}
	return s
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if r := []rune(s); len(r) > 300 {
		return string(r[:300]) + "..."
	}
	return s
}
