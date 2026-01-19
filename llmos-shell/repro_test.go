package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/creack/pty"
)

// TestReproduction acts as a test harness to verify the fix for the shell hanging issue.
// It runs the built binary in a PTY and checks for the "echo leak" issue.
func TestReproduction(t *testing.T) {
	// 1. Build the binary
	cmd := exec.Command("go", "build", "-o", "llmos-repro", ".")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to build: %v\n%s", err, output)
	}
	defer os.Remove("llmos-repro")

	// 2. Run the binary in a PTY
	llmosCmd := exec.Command("./llmos-repro")
	ptmx, err := pty.Start(llmosCmd)
	if err != nil {
		t.Fatalf("Failed to start llmos: %v", err)
	}
	defer func() { _ = ptmx.Close() }()

	// 3. Helper to read with timeout
	readUntil := func(substring string, timeout time.Duration) (string, error) {
		deadline := time.Now().Add(timeout)
		buf := make([]byte, 1024)
		var output []byte
		for time.Now().Before(deadline) {
			type readResult struct {
				n   int
				err error
			}
			ch := make(chan readResult, 1)
			go func() {
				n, err := ptmx.Read(buf)
				ch <- readResult{n, err}
			}()

			select {
			case res := <-ch:
				if res.err != nil {
					if res.err == io.EOF {
						return string(output), fmt.Errorf("EOF reached")
					}
					return string(output), res.err
				}
				output = append(output, buf[:res.n]...)
				sOutput := string(output)
				// Check if substring exists
				for i := 0; i < len(sOutput); i++ {
					if len(sOutput)-i >= len(substring) {
						if sOutput[i:i+len(substring)] == substring {
							return sOutput, nil
						}
					}
				}
			case <-time.After(time.Until(deadline)):
				return string(output), fmt.Errorf("timeout waiting for %q", substring)
			}
		}
		return string(output), fmt.Errorf("timeout")
	}

	// 4. Wait for initial prompt "llmos> "
	t.Log("Waiting for llmos prompt...")
	out, err := readUntil("llmos> ", 5*time.Second)
	if err != nil {
		t.Fatalf("Failed to see prompt: %v. Output: %q", err, out)
	}
	t.Logf("Got prompt. Output so far: %q", out)

	// 5. Send "ls"
	t.Log("Sending 'ls'...")
	_, err = ptmx.Write([]byte("ls\n"))
	if err != nil {
		t.Fatalf("Failed to write to pty: %v", err)
	}

	// 6. Expect output.
	// We wait to see "asking LLM" which indicates the command finished and LLM is being queried.
	t.Log("Waiting for output...")
	out, err = readUntil("asking LLM", 5*time.Second)
	if err != nil {
		t.Logf("Did not see 'asking LLM' (might have hung before? or just slow?): %v", err)
	}
	t.Logf("Output after ls: %q", out)

	// Verify if we see the leak (the export command being echoed)
	foundLeak := false
	if contains(out, "export PROMPT") || contains(out, "export PS1") {
		foundLeak = true
	}

	if foundLeak {
		t.Log("Reproduced issue: Found export command echo in output!")
		t.Fail()
	} else {
		t.Log("Did NOT reproduce issue: No export command echo found. (Fix working)")
	}

    // Check if it hangs
    t.Log("Sending 'pwd' to check if it hangs...")
    _, err = ptmx.Write([]byte("pwd\n"))
    if err != nil {
        t.Fatalf("Failed to write pwd: %v", err)
    }

    _, err = readUntil("llmos> ", 3*time.Second)
    if err != nil {
        t.Fatalf("It seems to hang (timeout waiting for next prompt).")
    } else {
        t.Log("It did not hang.")
    }
}

func contains(s, substr string) bool {
    for i := 0; i < len(s)-len(substr)+1; i++ {
        if s[i:i+len(substr)] == substr {
            return true
        }
    }
    return false
}
