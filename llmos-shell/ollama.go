package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type OllamaClient struct {
	BaseURL string
	Model   string
	Context []string
}

type OllamaRequest struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	Stream bool   `json:"stream"`
}

type OllamaResponse struct {
	Response string `json:"response"`
	Done     bool   `json:"done"`
}

func NewOllamaClient(baseURL, model string) *OllamaClient {
	if baseURL == "" {
		baseURL = "http://localhost:11434"
	}
	if model == "" {
		model = "qwen3-coder:30b"
	}
	return &OllamaClient{
		BaseURL: baseURL,
		Model:   model,
		Context: []string{},
	}
}

// AddContext adds a command and its output to the context.
// It also handles eviction if the context gets too big.
// For simplicity, let's limit to N lines.
func (c *OllamaClient) AddContext(command, output string) {
	// Format: "$ command\noutput"
	entry := fmt.Sprintf("$ %s\n%s", command, output)
	lines := strings.Split(entry, "\n")
	c.Context = append(c.Context, lines...)

	// Evict if too many lines
	// Let's say 500 lines max for now.
	maxLines := 500
	if len(c.Context) > maxLines {
		c.Context = c.Context[len(c.Context)-maxLines:]
	}
}

func (c *OllamaClient) GenerateResponse() (string, error) {
	// Construct the full prompt from context
	fullPrompt := strings.Join(c.Context, "\n") + "\n\nExplain the above or suggest the next step:"

	reqBody := OllamaRequest{
		Model:  c.Model,
		Prompt: fullPrompt,
		Stream: false, // We want the full response at once for now
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	resp, err := http.Post(fmt.Sprintf("%s/api/generate", c.BaseURL), "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("ollama api error: %s - %s", resp.Status, string(body))
	}

	var ollamaResp OllamaResponse
	if err := json.NewDecoder(resp.Body).Decode(&ollamaResp); err != nil {
		return "", err
	}

	return ollamaResp.Response, nil
}
