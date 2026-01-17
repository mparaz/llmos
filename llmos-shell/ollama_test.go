package main

import (
	"strings"
	"testing"
)

func TestAddContextEviction(t *testing.T) {
	client := NewOllamaClient("", "")

	// Add 600 lines
	for i := 0; i < 600; i++ {
		client.AddContext("cmd", "output")
	}

	if len(client.Context) > 500 {
		t.Errorf("Context size should be <= 500, got %d", len(client.Context))
	}
}

func TestContextFormatting(t *testing.T) {
	client := NewOllamaClient("", "")
	client.AddContext("echo hello", "hello")

	expectedStart := "$ echo hello"
	if !strings.HasPrefix(client.Context[0], expectedStart) {
		t.Errorf("Expected context to start with %q, got %q", expectedStart, client.Context[0])
	}
}
