//go:build windows && (amd64 || arm64)

package main

var (
	procSetWindowLongPtrW = user32Mod.NewProc("SetWindowLongPtrW")
	procCallWindowProcW   = user32Mod.NewProc("CallWindowProcW")
)

const gwlWndProc = ^uintptr(3) // GWLP_WNDPROC = -4

func setWindowProcSubclass(hwnd, callback uintptr) uintptr {
	if hwnd == 0 || callback == 0 || procSetWindowLongPtrW.Find() != nil {
		return 0
	}
	prev, _, _ := procSetWindowLongPtrW.Call(hwnd, gwlWndProc, callback)
	return prev
}

func callPrevWindowProc(prev, hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	if prev == 0 || procCallWindowProcW.Find() != nil {
		return 0
	}
	ret, _, _ := procCallWindowProcW.Call(prev, hwnd, uintptr(msg), wParam, lParam)
	return ret
}
