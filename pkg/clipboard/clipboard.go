package clipboard

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

const clipboardTimeout = 2 * time.Second

func runWithTimeout(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), clipboardTimeout)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).Output()
}

var (
	mu   sync.Mutex
	last string
)

// Write stores text on the system clipboard when a helper is available,
// and always keeps a process-local copy for OSC 52 reads.
func Write(text string) {
	mu.Lock()
	last = text
	mu.Unlock()

	switch runtime.GOOS {
	case "darwin":
		cmd := exec.Command("pbcopy")
		cmd.Stdin = strings.NewReader(text)
		_ = cmd.Run()
	case "windows":
		cmd := exec.Command("clip")
		cmd.Stdin = strings.NewReader(text)
		_ = cmd.Run()
	default:
		if os.Getenv("WAYLAND_DISPLAY") != "" {
			if _, err := exec.LookPath("wl-copy"); err == nil {
				cmd := exec.Command("wl-copy")
				cmd.Stdin = strings.NewReader(text)
				if cmd.Run() == nil {
					return
				}
			}
		}
		if _, err := exec.LookPath("xclip"); err == nil {
			cmd := exec.Command("xclip", "-selection", "clipboard")
			cmd.Stdin = strings.NewReader(text)
			_ = cmd.Run()
		}
	}
}

// Read returns the system clipboard text, falling back to the last local write.
func Read() string {
	switch runtime.GOOS {
	case "darwin":
		out, err := runWithTimeout("pbpaste")
		if err == nil {
			return string(out)
		}
	case "windows":
		out, err := runWithTimeout("powershell", "-NoProfile", "-Command", "Get-Clipboard")
		if err == nil {
			return string(out)
		}
	default:
		if os.Getenv("WAYLAND_DISPLAY") != "" {
			if _, err := exec.LookPath("wl-paste"); err == nil {
				out, err := runWithTimeout("wl-paste", "-n")
				if err == nil {
					return string(out)
				}
			}
		}
		if _, err := exec.LookPath("xclip"); err == nil {
			out, err := runWithTimeout("xclip", "-selection", "clipboard", "-o")
			if err == nil {
				return string(out)
			}
		}
	}
	mu.Lock()
	defer mu.Unlock()
	return last
}
