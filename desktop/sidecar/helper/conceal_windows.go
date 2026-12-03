package helper

import (
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32              = syscall.NewLazyDLL("user32.dll")
	procEnumWindows     = user32.NewProc("EnumWindows")
	procWindowPID       = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible = user32.NewProc("IsWindowVisible")
	procClassName       = user32.NewProc("GetClassNameW")
	procShowWindow      = user32.NewProc("ShowWindow")
	procForeground      = user32.NewProc("SetForegroundWindow")

	enumMu  sync.Mutex
	enumPID uint32
	enumOut []uintptr
	enumCB  = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		var pid uint32
		_, _, _ = procWindowPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid != enumPID {
			return 1
		}
		if v, _, _ := procIsWindowVisible.Call(hwnd); v == 0 {
			return 1
		}
		var name [64]uint16
		_, _, _ = procClassName.Call(hwnd, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
		if strings.HasPrefix(syscall.UTF16ToString(name[:]), "Chrome_WidgetWin_") {
			enumOut = append(enumOut, hwnd)
		}
		return 1
	})
)

const (
	swHide = 0
	swShow = 5
)

// visibleWindows pid'in görünen tarayıcı pencereleri.
func visibleWindows(pid int) []uintptr {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumPID, enumOut = uint32(pid), nil
	_, _, _ = procEnumWindows.Call(enumCB, 0)
	return enumOut
}

func platformConceal(pid int, _ func()) func(show bool) {
	stop, done := make(chan struct{}), make(chan struct{})
	var covered []uintptr
	go func() {
		defer close(done)
		t := time.NewTicker(40 * time.Millisecond)
		defer t.Stop()
		for {
			for _, w := range visibleWindows(pid) {
				_, _, _ = procShowWindow.Call(w, swHide)
				covered = append(covered, w)
			}
			select {
			case <-stop:
				return
			case <-t.C:
			}
		}
	}()
	var once sync.Once
	return func(show bool) {
		once.Do(func() {
			close(stop)
			<-done
			if !show {
				return
			}
			for _, w := range covered {
				_, _, _ = procShowWindow.Call(w, swShow)
				_, _, _ = procForeground.Call(w)
			}
		})
	}
}

// openUserBrowser Windows'ta gerekmez: ayrı profil, kullanıcının tarayıcısına karışmaz.
func openUserBrowser(string, string) bool { return false }
