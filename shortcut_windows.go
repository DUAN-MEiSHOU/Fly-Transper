package main

import (
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var user32 = syscall.NewLazyDLL("user32.dll")
var kernel32 = syscall.NewLazyDLL("kernel32.dll")

// Called only on an explicit hotkey press, never on clipboard changes.
func clipboardText() string {
	if ok, _, _ := user32.NewProc("OpenClipboard").Call(0); ok == 0 {
		return ""
	}
	defer user32.NewProc("CloseClipboard").Call()
	h, _, _ := user32.NewProc("GetClipboardData").Call(13) // CF_UNICODETEXT
	if h == 0 {
		return ""
	}
	size, _, _ := kernel32.NewProc("GlobalSize").Call(h)
	if size < 2 {
		return ""
	}
	ptr, _, _ := kernel32.NewProc("GlobalLock").Call(h)
	if ptr == 0 {
		return ""
	}
	defer kernel32.NewProc("GlobalUnlock").Call(h)
	buf := make([]uint16, min(size/2, maxText+1))
	kernel32.NewProc("RtlMoveMemory").Call(uintptr(unsafe.Pointer(&buf[0])), ptr, uintptr(2*len(buf)))
	for i, c := range buf {
		if c == 0 {
			return syscall.UTF16ToString(buf[:i])
		}
	}
	return ""
}

func (s *room) enableShortcut() bool {
	if s.shortcut != 0 {
		return true
	}
	ready := make(chan uint32)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		// Force creation of a message queue before publishing the thread ID.
		var msg struct {
			hwnd    uintptr
			id      uint32
			w, l    uintptr
			time    uint32
			x, y    int32
			private uint32
		}
		user32.NewProc("PeekMessageW").Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 0)
		ok, _, _ := user32.NewProc("RegisterHotKey").Call(0, 1, 0x4003, 'J')
		if ok == 0 {
			ready <- 0
			return
		}
		defer user32.NewProc("UnregisterHotKey").Call(0, 1)
		id, _, _ := kernel32.NewProc("GetCurrentThreadId").Call()
		ready <- uint32(id)
		get := user32.NewProc("GetMessageW")
		for {
			ret, _, _ := get.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(ret) <= 0 {
				return
			}
			if msg.id != 0x312 || msg.w != 1 {
				continue
			}
			s.Lock()
			active := s.shortcut == uint32(id) && time.Since(s.pc) < 40*time.Second
			s.Unlock()
			if !active {
				continue
			}
			t := clipboardText()
			s.Lock()
			if s.shortcut == uint32(id) {
				n := int64(len(t))
				if strings.TrimSpace(t) != "" && n <= maxText && s.used+n <= capacity && len(s.items)+s.busy < 100 {
					s.used += n
					s.add(item{ID: secret(), Text: t, Size: n, PC: true})
				} else {
					s.failed++
					s.signal()
				}
			}
			s.Unlock()
		}
	}()
	s.shortcut = <-ready
	return s.shortcut != 0
}
func (s *room) disableShortcut() {
	if s.shortcut != 0 {
		user32.NewProc("PostThreadMessageW").Call(uintptr(s.shortcut), 0x12, 0, 0)
		s.shortcut = 0
	}
}
