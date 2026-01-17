# LLM-Powered Shell

This is a proof-of-concept shell that wraps `zsh` and integrates with Ollama to provide LLM-powered insights for every command you run.

## Features

- **Wraps Zsh**: Runs `zsh` in a persistent PTY, maintaining state (variables, directories, etc.).
- **Ollama Integration**: Sends command history and output to Ollama to build context.
- **Context Awareness**: The LLM knows what you just did and can explain errors or suggest next steps.
- **Context Management**: Automatically evicts old context to stay within limits.

## Prerequisites

- Go 1.22+
- Zsh
- Ollama running locally (default: `http://localhost:11434`)

## Installation

```bash
git clone <repo>
cd llmos-shell
go mod download
go build -o llmos
```

## Usage

Start the shell:

```bash
./llmos
```

With custom Ollama address and model:

```bash
./llmos -addr http://localhost:11434 -model qwen3-coder:30b
```

## How it works

1. The Go program starts `zsh` in a pseudo-terminal (PTY).
2. It sets a unique "Sentinel Prompt" to detect when commands finish.
3. It uses a Go `readline` library for input.
4. When you type a command, it is sent to `zsh`.
5. Output is streamed to your terminal and captured.
6. The command and output are sent to the LLM to update its context.
7. The LLM provides a response/insight.
