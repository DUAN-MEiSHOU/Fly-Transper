package main

import (
	"syscall"
	"time"
	"unsafe"
)

// Signal an existing room without storing credentials on disk.
func claimSession(name string) (syscall.Handle, bool) {
	n, _ := syscall.UTF16PtrFromString(name)
	raw, _, err := kernel32.NewProc("CreateEventW").Call(0, 0, 0, uintptr(unsafe.Pointer(n)))
	handle := syscall.Handle(raw)
	if raw != 0 && err == syscall.Errno(183) {
		ok, _, _ := kernel32.NewProc("SetEvent").Call(raw)
		syscall.CloseHandle(handle)
		return 0, ok == 0
	}
	return handle, true
}

func openPage(link string) {
	target, _ := syscall.UTF16PtrFromString(link)
	result, _, _ := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW").Call(0, 0, uintptr(unsafe.Pointer(target)), 0, 0, 1)
	if result <= 32 {
		show("请在浏览器打开 " + link)
	}
}

func (s *room) awaitLaunch(event syscall.Handle, link string) {
	defer syscall.CloseHandle(event)
	for {
		status, err := syscall.WaitForSingleObject(event, syscall.INFINITE)
		if err != nil || status != 0 {
			return
		}
		select {
		case <-s.done:
			return
		default:
		}
		s.Lock()
		s.pc = time.Now()
		s.Unlock()
		openPage(link)
	}
}
