package emulator

import (
	"strings"
	"testing"
)

func TestPlainTextAndTrueColor(t *testing.T) {
	term := NewTerminal(20, 5)
	defer term.Close()
	p := NewParser(term)
	p.Process([]byte("Hello, \x1b[1;32mworld\x1b[0m!\r\n"))
	p.Process([]byte("\x1b[38;2;255;128;0morange\x1b[0m\r\n"))

	text := term.PlainText()
	if !strings.Contains(text, "Hello, world!") {
		t.Fatalf("plain text missing greeting: %q", text)
	}
	if !strings.Contains(text, "orange") {
		t.Fatalf("plain text missing truecolor line: %q", text)
	}

	term.Lock()
	defer term.Unlock()
	foundOrange := false
	for _, row := range term.Grid {
		for _, cell := range row {
			if cell.Char == 'o' && cell.FgColor == RGB(255, 128, 0) {
				foundOrange = true
			}
		}
	}
	if !foundOrange {
		t.Fatal("expected truecolor orange foreground on snapshot")
	}
}

func TestAltScreenAndScrollback(t *testing.T) {
	term := NewTerminal(10, 3)
	defer term.Close()
	p := NewParser(term)
	for i := 0; i < 10; i++ {
		p.Process([]byte("line\r\n"))
	}
	p.Process([]byte("\x1b[?1049hALT"))
	if !term.IsAltScreenActive() {
		t.Fatal("expected alternate screen")
	}
	if !strings.Contains(term.PlainText(), "ALT") {
		t.Fatalf("alt screen text missing: %q", term.PlainText())
	}
	p.Process([]byte("\x1b[?1049l"))
	if term.IsAltScreenActive() {
		t.Fatal("expected primary screen after exit")
	}

	term.ScrollUpLines(2)
	if !term.IsViewingScrollback() {
		t.Fatal("expected to be viewing scrollback")
	}
	term.ScrollToBottom()
	if term.IsViewingScrollback() {
		t.Fatal("expected viewport to return to the bottom")
	}
}

func TestHyperlinkOSC8(t *testing.T) {
	term := NewTerminal(40, 4)
	defer term.Close()
	p := NewParser(term)
	p.Process([]byte("\x1b]8;;https://example.com\x1b\\link\x1b]8;;\x1b\\"))
	uri := term.HyperlinkAt(0, 0)
	if uri != "https://example.com" {
		t.Fatalf("hyperlink uri = %q", uri)
	}
}

func TestResizeKeepsText(t *testing.T) {
	term := NewTerminal(20, 5)
	defer term.Close()
	NewParser(term).Process([]byte("resize-me"))
	term.Resize(40, 10)
	if term.Width != 40 || term.Height != 10 {
		t.Fatalf("size = %dx%d", term.Width, term.Height)
	}
	if !strings.Contains(term.PlainText(), "resize-me") {
		t.Fatalf("text lost after resize: %q", term.PlainText())
	}
}

func TestDECCOLMSnapshotDoesNotOverflow(t *testing.T) {
	term := NewTerminal(80, 24)
	defer term.Close()
	NewParser(term).Process([]byte("\x1b[?40h\x1b[?3hhello"))
	term.Lock()
	defer term.Unlock()
	if term.Width < 80 {
		t.Fatalf("width = %d", term.Width)
	}
	if len(term.Grid) == 0 || len(term.Grid[0]) != term.Width {
		t.Fatalf("grid width mismatch: grid=%d term=%d", len(term.Grid[0]), term.Width)
	}
}

func TestCtrlCEncoding(t *testing.T) {
	term := NewTerminal(20, 4)
	defer term.Close()
	got := term.EncodeKey(22, 2, "c", 'c') // Ghostty KEY_C, Ctrl
	if string(got) != "\x03" {
		t.Fatalf("legacy ctrl-c = %q", got)
	}
}

func TestSelectionCopy(t *testing.T) {
	term := NewTerminal(20, 3)
	defer term.Close()
	NewParser(term).Process([]byte("abcdef"))
	term.SelectRange(0, 0, 2, 0)
	got := strings.TrimSpace(term.SelectionText())
	if got != "abc" {
		t.Fatalf("selection = %q", got)
	}
}
