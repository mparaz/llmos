package main

import "testing"

func TestCleanOutput(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		command  string
		expected string
	}{
		{
			name:     "Normal echo with output",
			raw:      "ls\r\nfile1 file2\r\n",
			command:  "ls",
			expected: "file1 file2\r\n",
		},
		{
			name:     "Echo with multiple newlines",
			raw:      "ls\r\n\r\noutput\r\n",
			command:  "ls",
			expected: "output\r\n",
		},
		{
			name:     "No output (just echo)",
			raw:      "ls\r\n",
			command:  "ls",
			expected: "",
		},
		{
			name:     "No echo found",
			raw:      "output only\r\n",
			command:  "ls",
			expected: "output only\r\n",
		},
		{
			name:     "Partial match (not echo)",
			raw:      "lssss\r\n",
			command:  "ls",
			expected: "lssss\r\n",
		},
		{
			name: "Leading newlines",
			raw: "\r\nls\r\noutput",
			command: "ls",
			expected: "output",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := cleanOutput(tt.raw, tt.command)
			if got != tt.expected {
				t.Errorf("cleanOutput(%q, %q) = %q; want %q", tt.raw, tt.command, got, tt.expected)
			}
		})
	}
}
