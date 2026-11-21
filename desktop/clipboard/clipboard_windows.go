package clipboard

import (
	"fmt"
	"runtime"
	"time"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
	procEmptyClipboard             = user32.NewProc("EmptyClipboard")
	procSetClipboardData           = user32.NewProc("SetClipboardData")
	procGetClipboardData           = user32.NewProc("GetClipboardData")
	procGetClipboardSequenceNumber = user32.NewProc("GetClipboardSequenceNumber")
	procRegisterClipboardFormatW   = user32.NewProc("RegisterClipboardFormatW")
	procCreateWindowExW            = user32.NewProc("CreateWindowExW")
	procDestroyWindow              = user32.NewProc("DestroyWindow")

	procGlobalAlloc  = kernel32.NewProc("GlobalAlloc")
	procGlobalFree   = kernel32.NewProc("GlobalFree")
	procGlobalLock   = kernel32.NewProc("GlobalLock")
	procGlobalUnlock = kernel32.NewProc("GlobalUnlock")
	procGlobalSize   = kernel32.NewProc("GlobalSize")
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
	hwndMessage   = ^uintptr(2) // HWND_MESSAGE, (HWND)-3
)

// Formats that keep the text out of clipboard history, cloud clipboard and
// clipboard monitors. The first only has to be present; the other two hold
// a DWORD 0.
var markFormats = []struct {
	name string
	data []byte
}{
	{"ExcludeClipboardContentFromMonitorProcessing", []byte{0, 0, 0, 0}},
	{"CanIncludeInClipboardHistory", []byte{0, 0, 0, 0}},
	{"CanUploadToCloudClipboard", []byte{0, 0, 0, 0}},
}

func changeCount() uint64 {
	n, _, _ := procGetClipboardSequenceNumber.Call()
	return uint64(n)
}

// session holds the clipboard open with a hidden owner window. The
// clipboard belongs to a thread, so the goroutine stays on one until end.
// EmptyClipboard needs an owner window: without one, SetClipboardData fails.
type session struct{ hwnd uintptr }

func openSession() (*session, error) {
	runtime.LockOSThread()
	static, _ := windows.UTF16PtrFromString("STATIC")
	hwnd, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(static)), 0, 0,
		0, 0, 0, 0, hwndMessage, 0, 0, 0)
	if hwnd == 0 {
		runtime.UnlockOSThread()
		return nil, fmt.Errorf("clipboard: create owner window: %w", err)
	}
	// Another program may hold the clipboard for a moment.
	for i := 0; ; i++ {
		r, _, err := procOpenClipboard.Call(hwnd)
		if r != 0 {
			return &session{hwnd: hwnd}, nil
		}
		if i == 10 {
			procDestroyWindow.Call(hwnd)
			runtime.UnlockOSThread()
			return nil, fmt.Errorf("clipboard: open: %w", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (s *session) end() {
	procCloseClipboard.Call()
	procDestroyWindow.Call(s.hwnd)
	runtime.UnlockOSThread()
}

// set puts a copy of data on the clipboard in format.
func set(format uintptr, data []byte) error {
	h, _, err := procGlobalAlloc.Call(gmemMoveable, uintptr(len(data)))
	if h == 0 {
		return fmt.Errorf("clipboard: allocate: %w", err)
	}
	p, _, err := procGlobalLock.Call(h)
	if p == 0 {
		procGlobalFree.Call(h)
		return fmt.Errorf("clipboard: lock: %w", err)
	}
	copy(unsafe.Slice((*byte)(ptr(p)), len(data)), data)
	procGlobalUnlock.Call(h)
	if r, _, err := procSetClipboardData.Call(format, h); r == 0 {
		procGlobalFree.Call(h)
		return fmt.Errorf("clipboard: set data: %w", err)
	}
	return nil // the clipboard owns h now
}

// ptr turns an address returned by a system call into a pointer without
// tripping go vet's unsafeptr check; the memory is not managed by Go.
func ptr(addr uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&addr)) }

// utf16z returns text as UTF-16 with a terminating NUL, as bytes.
func utf16z(text []byte) ([]byte, error) {
	if !utf8.Valid(text) {
		return nil, fmt.Errorf("clipboard: text is not valid UTF-8")
	}
	buf := make([]byte, 0, 2*len(text)+2)
	for rest := text; len(rest) > 0; {
		r, size := utf8.DecodeRune(rest)
		rest = rest[size:]
		for _, u := range utf16.AppendRune(nil, r) {
			buf = append(buf, byte(u), byte(u>>8))
		}
	}
	return append(buf, 0, 0), nil
}

// putMarked empties the open clipboard and puts the marks and the text
// (UTF-16 with NUL) on it. On failure the clipboard is left empty.
func putMarked(text []byte) error {
	if r, _, err := procEmptyClipboard.Call(); r == 0 {
		return fmt.Errorf("clipboard: empty: %w", err)
	}
	// Marks first, so that no monitor sees the text without them.
	for _, m := range markFormats {
		name, _ := windows.UTF16PtrFromString(m.name)
		f, _, err := procRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(name)))
		if f == 0 {
			procEmptyClipboard.Call()
			return fmt.Errorf("clipboard: register %s: %w", m.name, err)
		}
		if err := set(f, m.data); err != nil {
			procEmptyClipboard.Call()
			return err
		}
	}
	if err := set(cfUnicodeText, text); err != nil {
		procEmptyClipboard.Call()
		return err
	}
	return nil
}

func writeSecret(text []byte) (uint64, error) {
	buf, err := utf16z(text)
	if err != nil {
		return 0, err
	}
	defer clear(buf)
	s, err := openSession()
	if err != nil {
		return 0, err
	}
	err = putMarked(buf)
	// Closing adds the formats Windows converts to (CF_TEXT and others),
	// which moves the counter again, so read it only after closing.
	s.end()
	if err != nil {
		return 0, err
	}
	return changeCount(), nil
}

func clearIf(mark uint64, replace []byte) (bool, error) {
	if changeCount() != mark {
		return false, nil
	}
	var buf []byte
	if replace != nil {
		var err error
		if buf, err = utf16z(replace); err != nil {
			return false, err
		}
	}
	s, err := openSession()
	if err != nil {
		return false, err
	}
	defer s.end()
	// Checked again while the clipboard is held, so nothing can slip in.
	if changeCount() != mark {
		return false, nil
	}
	// Overwrite the text before the system frees it.
	if h, _, _ := procGetClipboardData.Call(cfUnicodeText); h != 0 {
		if p, _, _ := procGlobalLock.Call(h); p != 0 {
			n, _, _ := procGlobalSize.Call(h)
			clear(unsafe.Slice((*byte)(ptr(p)), n))
			procGlobalUnlock.Call(h)
		}
	}
	if buf != nil {
		return true, putMarked(buf)
	}
	if r, _, err := procEmptyClipboard.Call(); r == 0 {
		return false, fmt.Errorf("clipboard: empty: %w", err)
	}
	return true, nil
}
