package main

import (
	"log"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"time"

	"github.com/emranhossain/terminal_go/pkg/clipboard"
	"github.com/emranhossain/terminal_go/pkg/config"
	"github.com/emranhossain/terminal_go/pkg/emulator"
	"github.com/emranhossain/terminal_go/pkg/input"
	"github.com/emranhossain/terminal_go/pkg/pty"
	"github.com/emranhossain/terminal_go/pkg/renderer"
	"github.com/hajimehoshi/ebiten/v2"
)

type appHost struct {
	mu      sync.Mutex
	manager *pty.Manager
	title   string
	rend    *renderer.GUIRenderer
	out     *ptyQueue
}

type ptyQueue struct {
	mu   sync.Mutex
	q    [][]byte
	wake chan struct{}
	m    *pty.Manager
}

func newPtyQueue(m *pty.Manager) *ptyQueue {
	p := &ptyQueue{wake: make(chan struct{}, 1), m: m}
	go p.loop()
	return p
}

func (p *ptyQueue) enqueue(data []byte) {
	if p == nil || len(data) == 0 {
		return
	}
	cp := append([]byte(nil), data...)
	p.mu.Lock()
	p.q = append(p.q, cp)
	p.mu.Unlock()
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *ptyQueue) loop() {
	for range p.wake {
		for {
			p.mu.Lock()
			if len(p.q) == 0 {
				p.mu.Unlock()
				break
			}
			chunk := p.q[0]
			p.q = p.q[1:]
			p.mu.Unlock()
			if p.m != nil {
				_, _ = p.m.Write(chunk)
			}
		}
	}
}

func (h *appHost) WritePty(data []byte) {
	h.mu.Lock()
	out := h.out
	h.mu.Unlock()
	if out != nil {
		out.enqueue(data)
	}
}

func (h *appHost) Bell() {}

func (h *appHost) SetTitle(title string) {
	h.mu.Lock()
	h.title = title
	h.mu.Unlock()
	if title == "" {
		title = "Gritty"
	}
	ebiten.SetWindowTitle(title)
}

func (h *appHost) ClipboardWrite(text string) { clipboard.Write(text) }
func (h *appHost) ClipboardRead() string      { return clipboard.Read() }

func main() {
	if os.Getenv("GRITTY_LOG") != "" {
		f, err := os.OpenFile("term.log", os.O_RDWR|os.O_CREATE|os.O_APPEND, 0666)
		if err == nil {
			log.SetOutput(f)
			defer f.Close()
		}
	}

	cfg := config.Load()
	if cfg.Theme == "dark" || cfg.Theme == "light" {
		_ = os.Setenv("TERM_THEME", cfg.Theme)
	}

	width, height := 80, 24
	host := &appHost{}
	rend, err := renderer.NewGUIRendererWithOptions("Gritty", width, height, cfg.FontSize, cfg.Padding)
	if err != nil {
		log.Fatalf("failed to create renderer: %v", err)
	}
	host.rend = rend

	term := emulator.NewTerminalWithHost(width, height, host)
	defer term.Close()
	parser := emulator.NewParser(term)

	shell := os.Getenv("SHELL")
	if shell == "" {
		if runtime.GOOS == "windows" {
			shell = "powershell.exe"
		} else {
			shell = "/bin/bash"
		}
	}

	_ = os.Setenv("TERM", "xterm-256color")
	_ = os.Setenv("COLORTERM", "truecolor")
	if os.Getenv("LANG") == "" {
		_ = os.Setenv("LANG", "en_US.UTF-8")
	}

	manager, err := pty.NewManager(shell, []string{"-l"})
	if err != nil {
		log.Fatalf("failed to start pty: %v", err)
	}
	defer manager.Close()
	out := newPtyQueue(manager)
	host.mu.Lock()
	host.manager = manager
	host.out = out
	host.mu.Unlock()
	term.SetScrollbackLines(cfg.ScrollbackLines)
	rend.SyncTheme(term)

	cellW, cellH := rend.CellSize()
	manager.Resize(uint16(height), uint16(width))
	term.ResizePixels(width, height, cellW, cellH)

	done := make(chan struct{})

	curCols, curRows := width, height
	rend.SetResizeHandler(func(cols, rows int) {
		curCols, curRows = cols, rows
		cw, ch := rend.CellSize()
		term.ResizePixels(cols, rows, cw, ch)
		manager.Resize(uint16(rows), uint16(cols))
	})

	send := func(data []byte) {
		if len(data) == 0 {
			return
		}
		term.ScrollToBottom()
		out.enqueue(data)
	}

	var pendingPaste string
	var pendingPasteAt time.Time
	pasteText := func(text string) {
		if text == "" {
			return
		}
		rejected, _ := term.Paste(text, false)
		if !rejected {
			pendingPaste = ""
			term.ScrollToBottom()
			return
		}
		if pendingPaste == text && time.Since(pendingPasteAt) < 5*time.Second {
			_, _ = term.Paste(text, true)
			pendingPaste = ""
			term.ScrollToBottom()
			return
		}
		pendingPaste = text
		pendingPasteAt = time.Now()
		ebiten.SetWindowTitle("Gritty: paste again within 5s to confirm")
	}

	rend.SetKeyHandler(func(key ebiten.Key) {
		mods := input.CurrentMods()
		ctrlShift := mods&input.ModCtrl != 0 && mods&input.ModShift != 0
		super := mods&input.ModSuper != 0

		if (ctrlShift && key == ebiten.KeyC) || (super && key == ebiten.KeyC) {
			if text := term.SelectionText(); text != "" {
				clipboard.Write(text)
			}
			return
		}
		if (ctrlShift && key == ebiten.KeyV) || (super && key == ebiten.KeyV) {
			pasteText(clipboard.Read())
			return
		}

		scrollbackActive := term.IsViewingScrollback()
		altScreenActive := term.IsAltScreenActive()
		shift := mods&input.ModShift != 0

		switch key {
		case ebiten.KeyUp:
			if !altScreenActive && (shift || scrollbackActive) {
				term.ScrollUpLines(1)
				return
			}
		case ebiten.KeyDown:
			if !altScreenActive && (shift || scrollbackActive) {
				term.ScrollDownLines(1)
				return
			}
		case ebiten.KeyPageUp:
			if !altScreenActive {
				term.ScrollPageUp()
				return
			}
		case ebiten.KeyPageDown:
			if !altScreenActive {
				term.ScrollPageDown()
				return
			}
		case ebiten.KeyHome:
			if !altScreenActive && scrollbackActive {
				term.ScrollToTop()
				return
			}
		case ebiten.KeyEnd:
			if !altScreenActive && scrollbackActive {
				term.ScrollToBottom()
				return
			}
		}

		// Printable letters without ctrl/alt are delivered by the rune handler.
		if key >= ebiten.KeyA && key <= ebiten.KeyZ && mods&(input.ModCtrl|input.ModAlt|input.ModSuper) == 0 {
			return
		}
		if key == ebiten.KeySpace && mods&(input.ModCtrl|input.ModAlt) == 0 {
			return
		}

		code, ok := input.MapEbitenKey(key)
		if !ok {
			return
		}
		unshifted, text := input.CharacterMeta(key, mods)
		send(term.EncodeKey(code, mods, text, unshifted))
	})

	rend.SetRuneHandler(func(rn rune) {
		mods := input.CurrentMods()
		if mods&(input.ModCtrl|input.ModSuper) != 0 {
			return
		}
		term.ScrollToBottom()
		out.enqueue([]byte(string(rn)))
	})

	var scrollAccum float64
	rend.SetWheelHandler(func(dx, dy float64) {
		_ = dx
		if term.MouseTracking() || term.IsAltScreenActive() {
			lines := int(dy)
			if dy > 0 && lines == 0 {
				lines = 1
			}
			if dy < 0 && lines == 0 {
				lines = -1
			}
			seq := []byte("\x1b[A")
			if lines < 0 {
				seq = []byte("\x1b[B")
				lines = -lines
			}
			for i := 0; i < lines; i++ {
				out.enqueue(seq)
			}
			return
		}
		scrollAccum += dy
		if scrollAccum >= 1.0 {
			n := int(scrollAccum)
			scrollAccum -= float64(n)
			term.ScrollUpLines(n)
		} else if scrollAccum <= -1.0 {
			n := int(-scrollAccum)
			scrollAccum += float64(n)
			term.ScrollDownLines(n)
		}
	})

	var selActive bool
	var selX, selY int
	rend.SetMouseHandler(func(ev renderer.MouseEvent) {
		mods := ev.Mods
		tracking := term.MouseTracking()
		if tracking && mods&input.ModShift == 0 {
			cw, ch := rend.CellSize()
			originX, originY := rend.FramebufferOrigin()
			send(term.EncodeMouse(ev.Action, ev.Button, mods, ev.X, ev.Y, curCols*cw+2*originX, curRows*ch+2*originY, cw, ch, originX, originY, ev.AnyButton))
			return
		}
		if ev.Button == 1 && ev.Action == 0 {
			if mods&input.ModCtrl != 0 {
				if uri := term.HyperlinkAt(ev.Col, ev.Row); uri != "" {
					openURL(uri)
					return
				}
			}
			selActive = true
			selX, selY = ev.Col, ev.Row
			term.ClearSelection()
			return
		}
		if selActive && ev.Action == 2 && ev.AnyButton {
			term.SelectRange(selX, selY, ev.Col, ev.Row)
			return
		}
		if ev.Button == 1 && ev.Action == 1 && selActive {
			selActive = false
			term.SelectRange(selX, selY, ev.Col, ev.Row)
			if cfg.CopyOnSelect {
				if text := term.SelectionText(); text != "" {
					clipboard.Write(text)
				}
			}
		}
		if ev.Button == 3 && ev.Action == 0 {
			pasteText(clipboard.Read())
		}
	})

	go func() {
		buf := make([]byte, 32768)
		for {
			n, err := manager.Read(buf)
			if err != nil {
				close(done)
				return
			}
			if n > 0 {
				parser.Process(buf[:n])
			}
		}
	}()

	go func() {
		<-done
		os.Exit(0)
	}()

	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				term.Compress()
			}
		}
	}()

	rend.ShowAndRun(term)
}

func openURL(uri string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", uri)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", uri)
	default:
		cmd = exec.Command("xdg-open", uri)
	}
	_ = cmd.Start()
}
