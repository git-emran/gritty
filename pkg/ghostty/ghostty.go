package ghostty

/*
#include "bridge.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"unsafe"
)

const (
	CellBold      = C.GRITTY_CELL_BOLD
	CellItalic    = C.GRITTY_CELL_ITALIC
	CellUnderline = C.GRITTY_CELL_UNDERLINE
	CellInverse   = C.GRITTY_CELL_INVERSE
	CellFaint     = C.GRITTY_CELL_FAINT
	CellStrike    = C.GRITTY_CELL_STRIKE
	CellInvisible = C.GRITTY_CELL_INVISIBLE
)

const (
	DirtyClean   = 0
	DirtyPartial = 1
	DirtyFull    = 2
)

// Cell is one rendered viewport cell.
type Cell struct {
	Text      string
	Width     uint8
	Flags     uint8
	Selected  bool
	Hyperlink bool
	WideTail  bool
	FgR       uint8
	FgG       uint8
	FgB       uint8
	BgR       uint8
	BgG       uint8
	BgB       uint8
}

// Frame is a snapshot of the visible terminal.
type Frame struct {
	Cols          int
	Rows          int
	CursorX       int
	CursorY       int
	CursorVisible bool
	CursorInView  bool
	CursorStyle   uint8
	Dirty         uint8
	FgR, FgG, FgB uint8
	BgR, BgG, BgB uint8
	DirtyRows     []bool
	Cells         []Cell
}

// Terminal wraps a libghostty-vt instance.
type Terminal struct {
	ptr      *C.gritty_term
	hostID   uintptr
	cols     int
	rows     int
	frame    Frame
	cells    *C.gritty_cell
	dirty    *C.uint8_t
	cellCap  int
	dirtyCap int
}

func New(cols, rows int, host Host) (*Terminal, error) {
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	id := registerHost(host)
	ptr := C.gritty_term_new(C.uint16_t(cols), C.uint16_t(rows), C.uintptr_t(id))
	if ptr == nil {
		unregisterHost(id)
		return nil, errors.New("ghostty: failed to create terminal")
	}
	return &Terminal{ptr: ptr, hostID: id, cols: cols, rows: rows}, nil
}

func (t *Terminal) Close() {
	if t == nil || t.ptr == nil {
		return
	}
	C.gritty_term_free(t.ptr)
	t.ptr = nil
	if t.cells != nil {
		C.free(unsafe.Pointer(t.cells))
		t.cells = nil
	}
	if t.dirty != nil {
		C.free(unsafe.Pointer(t.dirty))
		t.dirty = nil
	}
	unregisterHost(t.hostID)
}

func (t *Terminal) ensureBuffers(cols, rows int) {
	need := cols * rows
	if need < 1 {
		need = 1
	}
	if t.cellCap < need {
		if t.cells != nil {
			C.free(unsafe.Pointer(t.cells))
		}
		t.cells = (*C.gritty_cell)(C.malloc(C.size_t(need) * C.size_t(unsafe.Sizeof(C.gritty_cell{}))))
		t.cellCap = need
	}
	if t.dirtyCap < rows {
		if t.dirty != nil {
			C.free(unsafe.Pointer(t.dirty))
		}
		if rows < 1 {
			rows = 1
		}
		t.dirty = (*C.uint8_t)(C.malloc(C.size_t(rows)))
		t.dirtyCap = rows
	}
}

func (t *Terminal) Write(p []byte) {
	if t == nil || t.ptr == nil || len(p) == 0 {
		return
	}
	C.gritty_term_write(t.ptr, (*C.uint8_t)(unsafe.Pointer(&p[0])), C.size_t(len(p)))
}

func (t *Terminal) Resize(cols, rows, cellW, cellH int) error {
	if C.gritty_term_resize(t.ptr, C.uint16_t(cols), C.uint16_t(rows), C.uint32_t(cellW), C.uint32_t(cellH)) != 0 {
		return errors.New("ghostty: resize failed")
	}
	t.cols, t.rows = cols, rows
	return nil
}

func (t *Terminal) ScrollDelta(delta int) {
	C.gritty_term_scroll_delta(t.ptr, C.intptr_t(delta))
}

func (t *Terminal) ScrollTop()    { C.gritty_term_scroll_top(t.ptr) }
func (t *Terminal) ScrollBottom() { C.gritty_term_scroll_bottom(t.ptr) }

func (t *Terminal) SetScrollbackLines(n int) {
	C.gritty_term_set_scrollback_lines(t.ptr, C.size_t(n))
}

func (t *Terminal) SetColors(fg, bg, cursor [3]uint8) {
	C.gritty_term_set_colors(t.ptr, C.uint8_t(fg[0]), C.uint8_t(fg[1]), C.uint8_t(fg[2]),
		C.uint8_t(bg[0]), C.uint8_t(bg[1]), C.uint8_t(bg[2]),
		C.uint8_t(cursor[0]), C.uint8_t(cursor[1]), C.uint8_t(cursor[2]))
}

func (t *Terminal) SetPalette16(palette [16][3]uint8) {
	var rgb [48]C.uint8_t
	for i := 0; i < 16; i++ {
		rgb[i*3] = C.uint8_t(palette[i][0])
		rgb[i*3+1] = C.uint8_t(palette[i][1])
		rgb[i*3+2] = C.uint8_t(palette[i][2])
	}
	C.gritty_term_set_palette16(t.ptr, &rgb[0])
}

func (t *Terminal) Size() (int, int) {
	var cols, rows C.uint16_t
	if C.gritty_term_size(t.ptr, &cols, &rows) != 0 {
		return t.cols, t.rows
	}
	return int(cols), int(rows)
}

func (t *Terminal) Snapshot() (Frame, error) {
	if cols, rows := t.Size(); cols > 0 && rows > 0 {
		t.cols, t.rows = cols, rows
	}
	t.ensureBuffers(t.cols, t.rows)
	var cf C.gritty_frame
	cf.cells = t.cells
	cf.dirty_rows = t.dirty
	rc := C.gritty_term_snapshot(t.ptr, &cf, C.size_t(t.cellCap), C.size_t(t.dirtyCap))
	if rc == 1 {
		t.cols, t.rows = int(cf.cols), int(cf.rows)
		t.ensureBuffers(t.cols, t.rows)
		cf.cells = t.cells
		cf.dirty_rows = t.dirty
		rc = C.gritty_term_snapshot(t.ptr, &cf, C.size_t(t.cellCap), C.size_t(t.dirtyCap))
	}
	if rc != 0 {
		return Frame{}, errors.New("ghostty: snapshot failed")
	}
	cols, rows := int(cf.cols), int(cf.rows)
	need := cols * rows
	if need > t.cellCap || rows > t.dirtyCap {
		return Frame{}, errors.New("ghostty: snapshot buffer too small")
	}
	t.cols, t.rows = cols, rows

	frame := Frame{
		Cols:          cols,
		Rows:          rows,
		CursorX:       int(cf.cursor_x),
		CursorY:       int(cf.cursor_y),
		CursorVisible: cf.cursor_visible != 0,
		CursorInView:  cf.cursor_in_view != 0,
		CursorStyle:   uint8(cf.cursor_style),
		Dirty:         uint8(cf.dirty),
		FgR:           uint8(cf.fg_r),
		FgG:           uint8(cf.fg_g),
		FgB:           uint8(cf.fg_b),
		BgR:           uint8(cf.bg_r),
		BgG:           uint8(cf.bg_g),
		BgB:           uint8(cf.bg_b),
		DirtyRows:     make([]bool, rows),
		Cells:         make([]Cell, need),
	}
	for y := 0; y < rows; y++ {
		frame.DirtyRows[y] = *(*byte)(unsafe.Pointer(uintptr(unsafe.Pointer(t.dirty)) + uintptr(y))) != 0
	}
	cellSlice := unsafe.Slice(t.cells, need)
	for i := 0; i < need; i++ {
		c := cellSlice[i]
		text := ""
		if c.utf8_len > 0 {
			text = C.GoStringN((*C.char)(unsafe.Pointer(&c.utf8[0])), C.int(c.utf8_len))
		}
		frame.Cells[i] = Cell{
			Text:      text,
			Width:     uint8(c.width),
			Flags:     uint8(c.flags),
			Selected:  c.selected != 0,
			Hyperlink: c.hyperlink != 0,
			WideTail:  c.wide_tail != 0,
			FgR:       uint8(c.fg_r),
			FgG:       uint8(c.fg_g),
			FgB:       uint8(c.fg_b),
			BgR:       uint8(c.bg_r),
			BgG:       uint8(c.bg_g),
			BgB:       uint8(c.bg_b),
		}
	}
	t.frame = frame
	return frame, nil
}

func takeGhosttyBytes(ptr *C.uint8_t, n C.size_t) string {
	if ptr == nil || n == 0 {
		if ptr != nil {
			C.gritty_bytes_free(ptr, n)
		}
		return ""
	}
	s := C.GoStringN((*C.char)(unsafe.Pointer(ptr)), C.int(n))
	C.gritty_bytes_free(ptr, n)
	return s
}

func (t *Terminal) PlainText() string {
	var ptr *C.uint8_t
	var n C.size_t
	if C.gritty_term_plain(t.ptr, &ptr, &n) != 0 {
		return ""
	}
	return takeGhosttyBytes(ptr, n)
}

func (t *Terminal) HyperlinkAt(x, y int) string {
	var ptr *C.uint8_t
	var n C.size_t
	if C.gritty_term_hyperlink(t.ptr, C.uint16_t(x), C.uint16_t(y), &ptr, &n) != 0 {
		return ""
	}
	if ptr == nil || n == 0 {
		return ""
	}
	s := C.GoStringN((*C.char)(unsafe.Pointer(ptr)), C.int(n))
	C.gritty_malloc_free(unsafe.Pointer(ptr))
	return s
}

func (t *Terminal) SelectionText() string {
	var ptr *C.uint8_t
	var n C.size_t
	if C.gritty_term_selection_text(t.ptr, &ptr, &n) != 0 {
		return ""
	}
	return takeGhosttyBytes(ptr, n)
}

func (t *Terminal) SelectRange(x0, y0, x1, y1 int) {
	C.gritty_term_select_range(t.ptr, C.uint16_t(x0), C.uint16_t(y0), C.uint16_t(x1), C.uint16_t(y1))
}

func (t *Terminal) ClearSelection() {
	C.gritty_term_clear_selection(t.ptr)
}

func (t *Terminal) MouseTracking() bool {
	return C.gritty_term_mouse_tracking(t.ptr) != 0
}

func (t *Terminal) AltScreen() bool {
	return C.gritty_term_alt_screen(t.ptr) != 0
}

func (t *Terminal) ViewportActive() bool {
	return C.gritty_term_viewport_active(t.ptr) != 0
}

func (t *Terminal) EncodeKey(key, mods int, utf8 string, unshifted rune) []byte {
	var buf [128]C.uint8_t
	var written C.size_t
	var ptr *C.uint8_t
	if len(utf8) > 0 {
		b := []byte(utf8)
		ptr = (*C.uint8_t)(unsafe.Pointer(&b[0]))
		if C.gritty_term_encode_key(t.ptr, C.int(key), C.int(mods), ptr, C.size_t(len(b)), C.uint32_t(unshifted), &buf[0], 128, &written) != 0 {
			return nil
		}
	} else if C.gritty_term_encode_key(t.ptr, C.int(key), C.int(mods), nil, 0, C.uint32_t(unshifted), &buf[0], 128, &written) != 0 {
		return nil
	}
	if written == 0 {
		return nil
	}
	out := make([]byte, int(written))
	for i := 0; i < int(written); i++ {
		out[i] = byte(buf[i])
	}
	return out
}

func (t *Terminal) EncodeMouse(action, button, mods int, x, y float32, screenW, screenH, cellW, cellH, padX, padY int, anyButton bool) []byte {
	var buf [128]C.uint8_t
	var written C.size_t
	ab := 0
	if anyButton {
		ab = 1
	}
	if C.gritty_term_encode_mouse(t.ptr, C.int(action), C.int(button), C.int(mods), C.float(x), C.float(y),
		C.uint32_t(screenW), C.uint32_t(screenH), C.uint32_t(cellW), C.uint32_t(cellH), C.uint32_t(padX), C.uint32_t(padY),
		C.int(ab), &buf[0], 128, &written) != 0 {
		return nil
	}
	if written == 0 {
		return nil
	}
	out := make([]byte, int(written))
	for i := 0; i < int(written); i++ {
		out[i] = byte(buf[i])
	}
	return out
}

// Paste writes clipboard text to the pty. Returns rejected=true if the paste
// looks unsafe and allowUnsafe is false.
func (t *Terminal) Paste(text string, allowUnsafe bool) (rejected bool, err error) {
	if text == "" {
		return false, nil
	}
	cs := C.CString(text)
	defer C.free(unsafe.Pointer(cs))
	allow := 0
	if allowUnsafe {
		allow = 1
	}
	rc := C.gritty_term_paste(t.ptr, cs, C.size_t(len(text)), C.int(allow))
	if rc == 1 {
		return true, nil
	}
	if rc != 0 {
		return false, errors.New("ghostty: paste failed")
	}
	return false, nil
}

func (t *Terminal) Compress() { C.gritty_term_compress(t.ptr) }

func (t *Terminal) MemoryBytes() uint64 {
	return uint64(C.gritty_term_memory_bytes(t.ptr))
}
