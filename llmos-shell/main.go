package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/chzyer/readline"
	"github.com/creack/pty"
)

const (
	SentinelPrompt = "LLMOS_SENTINEL_PROMPT> "
)

func main() {
	ollamaAddr := flag.String("addr", "http://localhost:11434", "Ollama API address")
	ollamaModel := flag.String("model", "qwen3-coder:30b", "Ollama model to use")
	flag.Parse()

	// Initialize Ollama client
	// Note: User asked for "qwen3-coder:30b" default, but standard is qwen2.5-coder usually.
	// I'll stick to what user asked if it exists, but the prompt said "qwen3-coder:30b default".
	// Wait, qwen2.5 is out, qwen3 I don't think exists yet?
	// The prompt said: "use its default) and the model (qwen3-coder:30b default)".
	// I will use "qwen3-coder:30b" as requested, assuming the user knows what they have.
	// Actually, I'll update the default in the flag.

	// Re-parsing to update default if needed, but flag.String takes default as arg.
	// Let's correct the default in the var declaration above if I can edit previous lines,
	// but I already wrote it. I'll just change it in the next step or assume the user overrides it.
	// Wait, I am writing the replacement now.

	llm := NewOllamaClient(*ollamaAddr, *ollamaModel)

	// 1. Start shell in a PTY
	shell := "zsh"
	if _, err := exec.LookPath("zsh"); err != nil {
		if _, err := exec.LookPath("bash"); err == nil {
			shell = "bash"
		}
	}
	cmd := exec.Command(shell)
	// We might want to disable ZLE (Zsh Line Editor) if we are sending full lines?
	// But if we want it to behave like a shell inside, maybe we keep it.
	// However, since we are using our own readline, we probably want zsh to be "dumb" regarding editing,
	// but "smart" regarding execution (colors, etc).
	// Actually, if we send commands via PTY, zsh will try to be interactive.
	// Let's see.

	ptmx, err := pty.Start(cmd)
	if err != nil {
		log.Fatalf("Failed to start zsh: %s", err)
	}
	defer func() { _ = ptmx.Close() }()

	// Wait a bit for zsh to start and possibly print its initial prompt
	time.Sleep(100 * time.Millisecond)

	// Attempt to disable echo
	// We can do this by sending "stty -echo\n" to the shell, but that might be visible in history?
	// Better to just accept the echo or try to filter it in output logic.
	// Since `zsh` is interactive, it manages its own TTY settings.
	// If we filter it in the output stream, it's cleaner.

	// Set the prompt to our sentinel
	// We use PROMPT and RPROMPT to ensure we have a clean state.
	// We accept that this might override user's fancy prompt.
	// We send a newline first to ensure we are on a new line.
	// We split the prompt setting into two commands to avoid the echo of the command
	// containing the full SentinelPrompt, which would cause readUntilPrompt to return early.
	sentinelPart1 := SentinelPrompt[:len(SentinelPrompt)/2]
	sentinelPart2 := SentinelPrompt[len(SentinelPrompt)/2:]

	var setupCmds []string
	if shell == "zsh" {
		setupCmds = []string{
			fmt.Sprintf("export PROMPT='%s'", sentinelPart1),
			fmt.Sprintf("export PROMPT+='%s'; export RPROMPT=''", sentinelPart2),
		}
	} else {
		setupCmds = []string{
			fmt.Sprintf("export PS1='%s'", sentinelPart1),
			fmt.Sprintf("export PS1+='%s'", sentinelPart2),
		}
	}

	for _, cmd := range setupCmds {
		_, _ = ptmx.Write([]byte(cmd + "\n"))
	}

	// Read until we see the prompt for the first time (after our export command runs)
	// The export command itself will be echoed, then executed, then the prompt will appear.
	// We just drain everything until we see the prompt.
	if err := readUntilPrompt(ptmx); err != nil {
		log.Fatalf("Failed to set up shell: %v", err)
	}

	// 2. Determine input source (interactive or arguments)
	var inputSource func() (string, error)

	if len(os.Args) > 1 {
		// Non-interactive mode (for testing)
		commands := os.Args[1:]
		current := 0
		inputSource = func() (string, error) {
			if current >= len(commands) {
				return "", io.EOF
			}
			cmd := commands[current]
			current++
			return cmd, nil
		}
	} else {
		// Interactive mode
		rl, err := readline.NewEx(&readline.Config{
			Prompt:          "llmos> ",
			HistoryFile:     "/tmp/llmos_history",
			AutoComplete:    nil, // TODO: Maybe implement basic file completion later
			InterruptPrompt: "^C",
			EOFPrompt:       "exit",
		})
		if err != nil {
			log.Fatalf("Failed to setup readline: %v", err)
		}
		defer rl.Close()
		inputSource = func() (string, error) {
			line, err := rl.Readline()
			if err == readline.ErrInterrupt {
				if len(line) == 0 {
					return "", io.EOF // Treat Ctrl+C on empty line as exit
				}
				return "", nil // Ignore Ctrl+C on non-empty line
			}
			return line, err
		}
	}

	// 3. Main Loop
	for {
		line, err := inputSource()
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Printf("Error reading input: %v", err)
			continue
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		if line == "exit" {
			break
		}

		// Send command to zsh
		_, err = ptmx.Write([]byte(line + "\n"))
		if err != nil {
			log.Printf("Failed to write to shell: %v", err)
			break
		}

		// Read output
		output, err := readCommandOutput(ptmx, line)
		if err != nil {
			log.Printf("Error reading output: %v", err)
			break
		}

		// Print output to user (it might contain ANSI codes, which is good)
		// fmt.Print(output) // Output is already streamed in readCommandOutput

		// Update LLM context
		llm.AddContext(line, output)

		// Ask LLM for insight
		fmt.Println("\n🤖 asking LLM...")
		resp, err := llm.GenerateResponse()
		if err != nil {
			// Don't fail the shell, just print error
			fmt.Printf("⚠️ LLM Error: %v\n", err)
		} else {
			fmt.Printf("\n%s\n", resp)
		}
	}
}

// readUntilPrompt reads from r until the SentinelPrompt is encountered.
// It discards the data.
func readUntilPrompt(r io.Reader) error {
	buf := make([]byte, 1024)
	var data []byte
	for {
		n, err := r.Read(buf)
		if err != nil {
			return err
		}
		data = append(data, buf[:n]...)
		if strings.Contains(string(data), SentinelPrompt) {
			return nil
		}
	}
}

// readCommandOutput reads from r until SentinelPrompt.
// It tries to strip the echoed command and the trailing prompt.
// It also streams output to stdout for real-time feedback.
func readCommandOutput(r io.Reader, command string) (string, error) {
	buf := make([]byte, 1024)
	var data []byte
	var printedLen int
	var echoChecked bool

	// We need to read until we see the prompt.
	// Note: The PTY might echo the command line + \n (or \r\n).

	for {
		n, err := r.Read(buf)
		if err != nil {
			return "", err
		}

		// Append to our buffer
		chunk := buf[:n]
		data = append(data, chunk...)

		// Check if we need to skip the echo in the printed output
		if !echoChecked {
			// Try to detect if the start of data matches command + newline
			sData := string(data)
			// Check if we have enough data to determine echo
			// At least command length + 1
			if len(sData) >= len(command)+1 {
				// Use the logic from cleanOutput effectively
				// But we need to be careful not to consume partial output if we are wrong.

				// Simple check: does it start with command?
				trimRaw := strings.TrimLeft(sData, "\r\n")
				if strings.HasPrefix(trimRaw, command) {
					// It looks like echo.
					// Find where the echo ends (newline)
					idx := strings.IndexAny(trimRaw[len(command):], "\r\n")
					if idx != -1 {
						// Found the end of echo line.
						// The echo length in original data:
						// We trimmed leading \r\n, so we need to account for that.
						leadingSkipped := len(sData) - len(trimRaw)
						echoEnd := leadingSkipped + len(command) + idx

						// Skip past the newline chars after echo
						for echoEnd < len(sData) && (sData[echoEnd] == '\r' || sData[echoEnd] == '\n') {
							echoEnd++
						}

						// Mark this part as "printed" (skipped)
						printedLen = echoEnd
						echoChecked = true
					} else {
						// Wait for more data to find the newline
					}
				} else {
					// Doesn't start with command, so no echo to skip
					echoChecked = true
				}
			}
		}

		// Check for prompt in the *entire* buffer
		sData := string(data)
		if idx := strings.LastIndex(sData, SentinelPrompt); idx >= 0 {
			// Found the prompt.
			// The content is everything before the prompt.
			content := sData[:idx]

			safePrintLimit := len(content)
			if safePrintLimit > printedLen {
				toPrint := data[printedLen:safePrintLimit]
				fmt.Print(string(toPrint))
				printedLen = safePrintLimit
			}

			// Clean up the content for return
			cleanContent := cleanOutput(content, command)
			return cleanContent, nil
		}

		// If prompt not found yet
		safePrintLimit := len(data) - len(SentinelPrompt)
		if safePrintLimit > printedLen {
			toPrint := data[printedLen:safePrintLimit]
			fmt.Print(string(toPrint))
			printedLen = safePrintLimit
		}
	}
}

func cleanOutput(rawOutput, command string) string {
	// PTY echo usually looks like: "command\r\noutput..."
	// Or sometimes just "command\r\n" if there is no output.

	// Normalize newlines for checking prefix
	// We want to handle cases where command is echoed with \r\n or just \n

	trimRaw := strings.TrimLeft(rawOutput, "\r\n")

	// Check if it starts with the command
	if strings.HasPrefix(trimRaw, command) {
		rest := trimRaw[len(command):]
		// The echo is typically followed by a newline.
		// It might be \r, \n, \r\n
		if len(rest) > 0 && (rest[0] == '\r' || rest[0] == '\n') {
			// Find the start of the next line (the actual output)
			if idx := strings.IndexFunc(rest, func(r rune) bool {
				return r != '\r' && r != '\n'
			}); idx != -1 {
				return rest[idx:]
			}
			// If rest is only newlines, then there is no output
			return ""
		}
		// If exact match with no trailing newline (unlikely for echo)
		if len(rest) == 0 {
			return ""
		}
	}

	return rawOutput
}
