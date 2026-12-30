package ghostty

/*
#include "bridge.h"
*/
import "C"

import (
	"sync"
	"unsafe"
)

// Host receives side effects from a libghostty terminal.
type Host interface {
	WritePty(data []byte)
	Bell()
	SetTitle(title string)
	ClipboardWrite(text string)
	ClipboardRead() string
}

var (
	hostsMu sync.RWMutex
	hosts           = map[uintptr]Host{}
	nextID  uintptr = 1
)

func registerHost(h Host) uintptr {
	hostsMu.Lock()
	defer hostsMu.Unlock()
	id := nextID
	nextID++
	if h != nil {
		hosts[id] = h
	}
	return id
}

func unregisterHost(id uintptr) {
	hostsMu.Lock()
	delete(hosts, id)
	hostsMu.Unlock()
}

func lookupHost(id uintptr) Host {
	hostsMu.RLock()
	defer hostsMu.RUnlock()
	return hosts[id]
}

//export gritty_host_write_pty
func gritty_host_write_pty(id C.uintptr_t, data *C.uint8_t, n C.size_t) {
	h := lookupHost(uintptr(id))
	if h == nil || n == 0 || data == nil {
		return
	}
	h.WritePty(C.GoBytes(unsafe.Pointer(data), C.int(n)))
}

//export gritty_host_bell
func gritty_host_bell(id C.uintptr_t) {
	if h := lookupHost(uintptr(id)); h != nil {
		h.Bell()
	}
}

//export gritty_host_title
func gritty_host_title(id C.uintptr_t, title *C.uint8_t, n C.size_t) {
	h := lookupHost(uintptr(id))
	if h == nil {
		return
	}
	if title == nil || n == 0 {
		h.SetTitle("")
		return
	}
	h.SetTitle(string(C.GoBytes(unsafe.Pointer(title), C.int(n))))
}

//export gritty_host_clipboard_write
func gritty_host_clipboard_write(id C.uintptr_t, text *C.uint8_t, n C.size_t) {
	h := lookupHost(uintptr(id))
	if h == nil {
		return
	}
	if text == nil || n == 0 {
		h.ClipboardWrite("")
		return
	}
	h.ClipboardWrite(string(C.GoBytes(unsafe.Pointer(text), C.int(n))))
}

//export gritty_host_clipboard_read
func gritty_host_clipboard_read(id C.uintptr_t, buf *C.uint8_t, bufLen C.size_t) C.size_t {
	h := lookupHost(uintptr(id))
	if h == nil || buf == nil || bufLen == 0 {
		return 0
	}
	text := h.ClipboardRead()
	if text == "" {
		return 0
	}
	n := len(text)
	if n > int(bufLen) {
		n = int(bufLen)
	}
	dst := unsafe.Slice((*byte)(unsafe.Pointer(buf)), int(bufLen))
	copy(dst, text[:n])
	return C.size_t(n)
}
