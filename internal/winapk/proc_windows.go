//go:build windows

package winapk

import (
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	winApkWindowClass = "WinApkAppWindow"
	wmClose           = 0x0010
	swShow            = 5
	swRestore         = 9
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procEnumWindows         = user32.NewProc("EnumWindows")
	procGetWindowThreadPID  = user32.NewProc("GetWindowThreadProcessId")
	procGetClassNameW       = user32.NewProc("GetClassNameW")
	procIsWindowVisible     = user32.NewProc("IsWindowVisible")
	procIsIconic            = user32.NewProc("IsIconic")
	procPostMessageW        = user32.NewProc("PostMessageW")
	procShowWindow          = user32.NewProc("ShowWindow")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")

	enumMu   sync.Mutex
	enumPID  uint32
	enumOut  []uintptr
	enumOnce sync.Once
	enumCB   uintptr
)

func hideConsole(cmd *exec.Cmd) {
	// CREATE_NO_WINDOW suppresses the console window for winapk.exe without
	// setting STARTF_USESHOWWINDOW/SW_HIDE, which would otherwise hide the
	// first ShowWindow call of a runtime-owned standalone Win32 window.
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}

// enumWindowsProc collects top-level `WinApkAppWindow` handles belonging to enumPID.
// Notes: registered once via sync.Once to avoid exhausting Go's fixed Windows callback table.
func enumWindowsProc(hwnd uintptr, _ uintptr) uintptr {
	var pid uint32
	_, _, _ = procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid != enumPID {
		return 1
	}
	var cls [64]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&cls[0])), uintptr(len(cls)))
	if n > 0 && windows.UTF16ToString(cls[:n]) == winApkWindowClass {
		enumOut = append(enumOut, hwnd)
	}
	return 1
}

// findAppWindows returns all top-level Win32 `WinApkAppWindow` HWNDs owned by pid.
func findAppWindows(pid int) []uintptr {
	if pid <= 0 {
		return nil
	}
	enumOnce.Do(func() {
		enumCB = syscall.NewCallback(enumWindowsProc)
	})
	enumMu.Lock()
	defer enumMu.Unlock()
	enumPID = uint32(pid)
	enumOut = enumOut[:0]
	_, _, _ = procEnumWindows.Call(enumCB, 0)
	if len(enumOut) == 0 {
		return nil
	}
	out := make([]uintptr, len(enumOut))
	copy(out, enumOut)
	return out
}

// hasVisibleAppWindow reports whether pid currently owns at least one visible
// runtime Win32 app window.
func hasVisibleAppWindow(pid int) bool {
	for _, hwnd := range findAppWindows(pid) {
		r, _, _ := procIsWindowVisible.Call(hwnd)
		if r != 0 {
			return true
		}
	}
	return false
}

// closeAppWindows posts WM_CLOSE to every runtime Win32 app window owned by pid
// so the bridge runs its Activity teardown and exits cleanly.
// Returns: true when at least one window was posted WM_CLOSE.
func closeAppWindows(pid int) bool {
	wins := findAppWindows(pid)
	if len(wins) == 0 {
		return false
	}
	posted := false
	for _, hwnd := range wins {
		r, _, _ := procPostMessageW.Call(hwnd, wmClose, 0, 0)
		if r != 0 {
			posted = true
		}
	}
	return posted
}

// focusAppWindow restores (if minimized) and raises pid's runtime Win32 app window.
// Returns: true when a window belonging to pid was found.
func focusAppWindow(pid int) bool {
	wins := findAppWindows(pid)
	if len(wins) == 0 {
		return false
	}
	target := wins[0]
	for _, hwnd := range wins {
		if r, _, _ := procIsWindowVisible.Call(hwnd); r != 0 {
			target = hwnd
			break
		}
	}
	if r, _, _ := procIsIconic.Call(target); r != 0 {
		_, _, _ = procShowWindow.Call(target, swRestore)
	} else {
		_, _, _ = procShowWindow.Call(target, swShow)
	}
	_, _, _ = procSetForegroundWindow.Call(target)
	return true
}

// HasVCRedist reports whether the native ARM64 Microsoft Visual C++ v14
// runtime DLLs (`vcruntime140.dll` and `msvcp140.dll`) are available in System32.
func HasVCRedist() bool {
	for _, dll := range []string{"vcruntime140.dll", "msvcp140.dll"} {
		h, err := windows.LoadLibraryEx(dll, 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32|windows.DONT_RESOLVE_DLL_REFERENCES)
		if err != nil || h == 0 {
			return false
		}
		_ = windows.FreeLibrary(h)
	}
	return true
}
