package main

import (
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// The notification icon owns a separate Windows message queue. It follows
// the room lifetime and does not keep an idle transfer service running.
type trayWindowClass struct {
	style                              uint32
	proc                               uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
}
type trayIcon struct {
	size                uint32
	window              uintptr
	id, flags, callback uint32
	icon                uintptr
	tip                 [128]uint16
	state, mask         uint32
	info                [256]uint16
	timeout             uint32
	title               [64]uint16
	infoFlags           uint32
	guid                [16]byte
	balloon             uintptr
}

func wide(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func (s *room) tray(link string, ready chan<- bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const notify = 0x8001
	instance, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	icon, _, _ := user32.NewProc("LoadImageW").Call(instance, 1, 1, 0, 0, 0x8040)
	if icon == 0 {
		ready <- false
		return
	}
	ni := trayIcon{id: 1, flags: 7, callback: notify, icon: icon}
	ni.size = uint32(unsafe.Sizeof(ni))
	tip, _ := syscall.UTF16FromString("轻传 Fly · 单击打开，右键查看更多")
	copy(ni.tip[:], tip)
	shell := syscall.NewLazyDLL("shell32.dll").NewProc("Shell_NotifyIconW")
	restart, _, _ := user32.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(wide("TaskbarCreated"))))
	open := func() {
		s.Lock()
		s.pc = time.Now()
		s.Unlock()
		go openPage(link)
	}
	proc := syscall.NewCallback(func(hwnd, msg, w, l uintptr) uintptr {
		switch msg {
		case restart:
			if restart != 0 && ni.window != 0 {
				shell.Call(0, uintptr(unsafe.Pointer(&ni)))
			}
		case notify:
			if l == 0x202 {
				open()
			}
			if l == 0x205 {
				menu, _, _ := user32.NewProc("CreatePopupMenu").Call()
				if menu == 0 {
					return 0
				}
				defer user32.NewProc("DestroyMenu").Call(menu)
				add := user32.NewProc("AppendMenuW")
				add.Call(menu, 0, 1, uintptr(unsafe.Pointer(wide("打开轻传"))))
				add.Call(menu, 0x800, 0, 0)
				add.Call(menu, 0, 2, uintptr(unsafe.Pointer(wide("退出轻传…"))))
				var pos [2]int32
				user32.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&pos)))
				user32.NewProc("SetForegroundWindow").Call(hwnd)
				id, _, _ := user32.NewProc("TrackPopupMenu").Call(menu, 0x102, uintptr(pos[0]), uintptr(pos[1]), 0, hwnd, 0)
				user32.NewProc("PostMessageW").Call(hwnd, 0, 0, 0)
				if id == 1 {
					open()
				}
				if id == 2 {
					result, _, _ := user32.NewProc("MessageBoxW").Call(hwnd, uintptr(unsafe.Pointer(wide("将中断传输并清空临时记录，保留手机配对。确认退出？"))), uintptr(unsafe.Pointer(wide("轻传 Fly"))), 0x124)
					if result == 6 {
						s.stop()
					}
				}
			}
			return 0
		case 0x10:
			user32.NewProc("PostQuitMessage").Call(0)
			return 0
		}
		result, _, _ := user32.NewProc("DefWindowProcW").Call(hwnd, msg, w, l)
		return result
	})
	class := trayWindowClass{instance: instance, name: wide("FlyTransfer.Notify.3"), proc: proc}
	atom, _, _ := user32.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&class)))
	if atom == 0 {
		ready <- false
		return
	}
	defer user32.NewProc("UnregisterClassW").Call(atom, instance)
	hwnd, _, _ := user32.NewProc("CreateWindowExW").Call(0, atom, 0, 0, 0, 0, 0, 0, 0, 0, instance, 0)
	if hwnd == 0 {
		ready <- false
		return
	}
	defer user32.NewProc("DestroyWindow").Call(hwnd)
	ni.window = hwnd
	ok, _, _ := shell.Call(0, uintptr(unsafe.Pointer(&ni)))
	ready <- ok != 0
	if ok == 0 {
		return
	}
	defer shell.Call(2, uintptr(unsafe.Pointer(&ni)))
	go func() { <-s.done; user32.NewProc("PostMessageW").Call(hwnd, 0x10, 0, 0) }()
	var message [48]byte
	for {

		result, _, _ := user32.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if int32(result) <= 0 {
			break
		}
		user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&message)))
	}
}
