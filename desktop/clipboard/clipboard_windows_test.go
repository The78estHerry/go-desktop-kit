package clipboard

import (
	"testing"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procIsClipboardFormatAvailable = user32.NewProc("IsClipboardFormatAvailable")

// readText returns the clipboard text and whether each mark format is there.
func readText(t *testing.T) (string, []bool) {
	t.Helper()
	s, err := openSession()
	if err != nil {
		t.Skipf("no clipboard here: %v", err)
	}
	defer s.end()
	var marks []bool
	for _, m := range markFormats {
		name, _ := windows.UTF16PtrFromString(m.name)
		f, _, _ := procRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(name)))
		r, _, _ := procIsClipboardFormatAvailable.Call(f)
		marks = append(marks, r != 0)
	}
	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", marks
	}
	p, _, _ := procGlobalLock.Call(h)
	defer procGlobalUnlock.Call(h)
	n, _, _ := procGlobalSize.Call(h)
	u := unsafe.Slice((*uint16)(ptr(p)), n/2)
	for i, c := range u {
		if c == 0 {
			u = u[:i]
			break
		}
	}
	return string(utf16.Decode(u)), marks
}

// The test replaces whatever is on the clipboard of the person running it.
func TestWriteAndClear(t *testing.T) {
	const secret = "test-token-not-real-ü字🔑"
	s, err := WriteSecret([]byte(secret))
	if err != nil {
		t.Skipf("no clipboard here: %v", err)
	}
	got, marks := readText(t)
	if got != secret {
		t.Fatalf("clipboard holds %q, want %q", got, secret)
	}
	for i, ok := range marks {
		if !ok {
			t.Errorf("mark %s is missing", markFormats[i].name)
		}
	}
	if s.Changed() {
		t.Fatal("Changed right after writing")
	}
	if ok, err := s.Clear(); !ok || err != nil {
		t.Fatalf("Clear = %v, %v", ok, err)
	}
	if got, _ := readText(t); got != "" {
		t.Fatalf("clipboard still holds %q", got)
	}
	if ok, _ := s.Clear(); ok {
		t.Fatal("a second Clear cleared again")
	}
}

func TestClearKeepsNewerContent(t *testing.T) {
	old, err := WriteSecret([]byte("test-token-not-real-1"))
	if err != nil {
		t.Skipf("no clipboard here: %v", err)
	}
	newer, err := WriteSecret([]byte("test-token-not-real-2")) // the user copied something else
	if err != nil {
		t.Fatal(err)
	}
	defer newer.Clear()
	if !old.Changed() {
		t.Fatal("Changed is false after the clipboard was replaced")
	}
	if ok, _ := old.Clear(); ok {
		t.Fatal("Clear removed content written later")
	}
	if got, _ := readText(t); got != "test-token-not-real-2" {
		t.Fatalf("clipboard holds %q", got)
	}
}

func TestInvalidUTF8(t *testing.T) {
	if _, err := WriteSecret([]byte{0xff, 0xfe}); err == nil {
		t.Fatal("invalid UTF-8 was accepted")
	}
}

func TestReplace(t *testing.T) {
	s, err := WriteSecret([]byte("test-token-not-real"))
	if err != nil {
		t.Skipf("no clipboard here: %v", err)
	}
	if ok, err := s.Replace([]byte("cleared ✓")); !ok || err != nil {
		t.Fatalf("Replace = %v, %v", ok, err)
	}
	got, marks := readText(t)
	if got != "cleared ✓" {
		t.Fatalf("clipboard holds %q", got)
	}
	for i, ok := range marks {
		if !ok {
			t.Errorf("mark %s is missing on the replacement", markFormats[i].name)
		}
	}
	if ok, _ := s.Replace([]byte("again")); ok {
		t.Fatal("a second Replace replaced the replacement")
	}
	clearIf(changeCount(), nil)
}
