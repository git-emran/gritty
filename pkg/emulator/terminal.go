package emulator

import (
	"sync"
	"unicode/utf8"

	"github.com/emranhossain/terminal_go/pkg/ghostty"
)

// Color represents a 24-bit TrueColor. The high byte 0x01 marks RGB.
// ColorDefault keeps the previous sentinel so older renderer paths still work.
type Color uint32

const (
	ColorDefault Color = 0xFF000000
)

func RGB(r, g, b uint8) Color {
	return Color(0x01000000 | (uint32(r) << 16) | (uint32(g) << 8) | uint32(b))
}

// Cell represents a single character on the terminal grid with its styling.
type Cell struct {
	Char      rune
	Grapheme  string
	FgColor   Color
	BgColor   Color
	Bold      bool
	Italic    bool
	Underline bool
	Inverse   bool
	Faint     bool
	Strike    bool
	Wide      bool
	WideCont  bool
	Selected  bool
	Hyperlink bool
	Modified  bool
}

// Terminal is the emulator facade used by the renderer and PTY loop.
// VT parsing, screen state, and scrollback live in libghostty-vt.
type Terminal struct {
	Width  int
	Height int
	Grid   [][]Cell
	Cursor Cursor

	Scrollback    [][]Cell
	MaxScrollback int
	ViewOffset    int

	DirtyRows     []bool
	PendingScroll int
	ForceRedraw   bool
	UseAltScreen  bool
	cursorInView  bool

	host ghostty.Host
	vt   *ghostty.Terminal
	mu   sync.Mutex
}

// Cursor represents the current position and state of the cursor.
type Cursor struct {
	X int
	Y int
}

type nopHost struct{}

func (nopHost) WritePty([]byte)       {}
func (nopHost) Bell()                 {}
func (nopHost) SetTitle(string)       {}
func (nopHost) ClipboardWrite(string) {}
func (nopHost) ClipboardRead() string { return "" }

// NewTerminal creates a new Terminal with the specified dimensions.
func NewTerminal(width, height int) *Terminal {
	return NewTerminalWithHost(width, height, nopHost{})
}

// NewTerminalWithHost creates a terminal that can answer pty queries,
// clipboard requests, and title changes.
func NewTerminalWithHost(width, height int, host ghostty.Host) *Terminal {
	if host == nil {
		host = nopHost{}
	}
	vt, err := ghostty.New(width, height, host)
	if err != nil {
		panic(err)
	}
	t := &Terminal{
		Width:         width,
		Height:        height,
		MaxScrollback: 10000,
		ForceRedraw:   true,
		host:          host,
		vt:            vt,
	}
	t.allocGridLocked(width, height)
	t.syncLocked()
	return t
}

func (t *Terminal) allocGridLocked(width, height int) {
	t.Width = width
	t.Height = height
	t.Grid = make([][]Cell, height)
	t.DirtyRows = make([]bool, height)
	for y := 0; y < height; y++ {
		t.Grid[y] = make([]Cell, width)
		t.DirtyRows[y] = true
		for x := 0; x < width; x++ {
			t.Grid[y][x] = Cell{Char: ' ', FgColor: ColorDefault, BgColor: ColorDefault, Modified: true}
		}
	}
}

func (t *Terminal) syncLocked() {
	if t.vt == nil {
		return
	}
	frame, err := t.vt.Snapshot()
	if err != nil {
		return
	}
	if frame.Cols != t.Width || frame.Rows != t.Height {
		t.allocGridLocked(frame.Cols, frame.Rows)
	}
	t.UseAltScreen = t.vt.AltScreen()
	if t.vt.ViewportActive() {
		t.ViewOffset = 0
	} else if t.ViewOffset == 0 {
		t.ViewOffset = 1
	}
	t.cursorInView = frame.CursorInView
	if frame.CursorInView {
		t.Cursor = Cursor{X: frame.CursorX, Y: frame.CursorY}
	}
	force := frame.Dirty == ghostty.DirtyFull || t.ForceRedraw
	for y := 0; y < frame.Rows; y++ {
		dirty := force || (y < len(frame.DirtyRows) && frame.DirtyRows[y])
		if dirty {
			t.DirtyRows[y] = true
		}
		row := t.Grid[y]
		for x := 0; x < frame.Cols; x++ {
			src := frame.Cells[y*frame.Cols+x]
			ch := ' '
			if src.Text != "" {
				r, _ := utf8.DecodeRuneInString(src.Text)
				if r != utf8.RuneError {
					ch = r
				}
			}
			cell := Cell{
				Char:      ch,
				Grapheme:  src.Text,
				FgColor:   RGB(src.FgR, src.FgG, src.FgB),
				BgColor:   RGB(src.BgR, src.BgG, src.BgB),
				Bold:      src.Flags&ghostty.CellBold != 0,
				Italic:    src.Flags&ghostty.CellItalic != 0,
				Underline: src.Flags&ghostty.CellUnderline != 0 || src.Hyperlink,
				Inverse:   src.Flags&ghostty.CellInverse != 0,
				Faint:     src.Flags&ghostty.CellFaint != 0,
				Strike:    src.Flags&ghostty.CellStrike != 0,
				Wide:      src.Width > 1,
				WideCont:  src.WideTail,
				Selected:  src.Selected,
				Hyperlink: src.Hyperlink,
				Modified:  dirty,
			}
			row[x] = cell
		}
	}
	if force {
		t.ForceRedraw = true
	}
}

// Write feeds VT bytes from the pty into libghostty.
func (t *Terminal) Write(data []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.vt.Write(data)
}

// Close releases the libghostty terminal.
func (t *Terminal) Close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.vt != nil {
		t.vt.Close()
		t.vt = nil
	}
}

func (t *Terminal) ClearDirty() {
	for i := range t.DirtyRows {
		t.DirtyRows[i] = false
	}
}

func (t *Terminal) MarkCursorDirty() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.Cursor.Y >= 0 && t.Cursor.Y < t.Height {
		t.DirtyRows[t.Cursor.Y] = true
		if t.Cursor.X >= 0 && t.Cursor.X < t.Width {
			t.Grid[t.Cursor.Y][t.Cursor.X].Modified = true
		}
	}
}

func (t *Terminal) Resize(width, height int) {
	t.ResizePixels(width, height, 8, 16)
}

func (t *Terminal) ResizePixels(width, height, cellW, cellH int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	_ = t.vt.Resize(width, height, cellW, cellH)
	t.allocGridLocked(width, height)
	t.ForceRedraw = true
	t.PendingScroll = 0
	t.syncLocked()
}

func (t *Terminal) ScrollUpLines(lines int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if lines <= 0 {
		return
	}
	t.vt.ScrollDelta(-lines)
	t.ViewOffset += lines
	t.ForceRedraw = true
}

func (t *Terminal) ScrollDownLines(lines int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if lines <= 0 {
		return
	}
	t.vt.ScrollDelta(lines)
	t.ViewOffset -= lines
	if t.ViewOffset < 0 {
		t.ViewOffset = 0
	}
	t.ForceRedraw = true
}

func (t *Terminal) ScrollPageUp() {
	step := t.Height - 1
	if step < 1 {
		step = 1
	}
	t.ScrollUpLines(step)
}

func (t *Terminal) ScrollPageDown() {
	step := t.Height - 1
	if step < 1 {
		step = 1
	}
	t.ScrollDownLines(step)
}

func (t *Terminal) ScrollToBottom() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.vt.ScrollBottom()
	if t.ViewOffset == 0 {
		return
	}
	t.ViewOffset = 0
	t.ForceRedraw = true
}

func (t *Terminal) ScrollToTop() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.vt.ScrollTop()
	t.ViewOffset = 1
	t.ForceRedraw = true
}

func (t *Terminal) IsViewingScrollback() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return !t.vt.ViewportActive()
}

func (t *Terminal) IsAltScreenActive() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.vt.AltScreen()
}

func (t *Terminal) MouseTracking() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.vt.MouseTracking()
}

func (t *Terminal) RequestFullRedraw() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ForceRedraw = true
}

func (t *Terminal) ViewRow(y int) []Cell {
	if y < 0 || y >= len(t.Grid) {
		return nil
	}
	return t.Grid[y]
}

func (t *Terminal) CursorViewPosition() (x int, y int, ok bool) {
	if !t.cursorInView || t.Cursor.Y < 0 || t.Cursor.Y >= t.Height {
		return 0, 0, false
	}
	return t.Cursor.X, t.Cursor.Y, true
}

func (t *Terminal) Lock() {
	t.mu.Lock()
	t.syncLocked()
}

func (t *Terminal) Unlock() {
	t.mu.Unlock()
}

func (t *Terminal) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.vt.PlainText()
}

func (t *Terminal) EncodeKey(key, mods int, utf8Text string, unshifted rune) []byte {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.vt.EncodeKey(key, mods, utf8Text, unshifted)
}

func (t *Terminal) EncodeMouse(action, button, mods int, x, y float32, screenW, screenH, cellW, cellH, padX, padY int, anyButton bool) []byte {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.vt.EncodeMouse(action, button, mods, x, y, screenW, screenH, cellW, cellH, padX, padY, anyButton)
}

func (t *Terminal) Paste(text string, allowUnsafe bool) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.vt.Paste(text, allowUnsafe)
}

func (t *Terminal) SelectRange(x0, y0, x1, y1 int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.vt.SelectRange(x0, y0, x1, y1)
	t.ForceRedraw = true
}

func (t *Terminal) ClearSelection() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.vt.ClearSelection()
	t.ForceRedraw = true
}

func (t *Terminal) SelectionText() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.vt.SelectionText()
}

func (t *Terminal) HyperlinkAt(x, y int) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.vt.HyperlinkAt(x, y)
}

func (t *Terminal) SetColors(fg, bg, cursor [3]uint8) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.vt == nil {
		return
	}
	t.vt.SetColors(fg, bg, cursor)
}

func (t *Terminal) SetPalette16(palette [16][3]uint8) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.vt == nil {
		return
	}
	t.vt.SetPalette16(palette)
}

func (t *Terminal) SetScrollbackLines(n int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.vt == nil {
		return
	}
	t.MaxScrollback = n
	t.vt.SetScrollbackLines(n)
}

func (t *Terminal) Compress() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.vt == nil {
		return
	}
	t.vt.Compress()
}

func (t *Terminal) MemoryBytes() uint64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.vt.MemoryBytes()
}

func (t *Terminal) PlainText() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.vt.PlainText()
}

// PutChar is kept for compatibility with older call sites.
func (t *Terminal) PutChar(r rune) {
	t.Write([]byte(string(r)))
}

func (t *Terminal) Clear() {
	t.Write([]byte("\x1b[2J\x1b[H"))
}
