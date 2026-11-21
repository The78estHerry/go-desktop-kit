// Package clipboard puts a secret, such as a token, on the system clipboard
// for a short time, keeping it out of the places that would keep a copy.
//
//	s, err := clipboard.WriteSecret(token)
//	if errors.Is(err, clipboard.ErrUnavailable) {
//		// fall back to the GUI toolkit's clipboard, or do not offer copying
//	}
//	time.AfterFunc(30*time.Second, func() { s.Clear() })
//
// On Windows the text is marked so that clipboard history (Win+V), cloud
// clipboard and clipboard monitors skip it. On macOS it is marked as
// concealed and transient (org.nspasteboard.ConcealedType), which clipboard
// managers honor. Other platforms return ErrUnavailable.
//
// Clear only empties the clipboard while it still holds this secret, so
// anything the user copies afterwards is left alone. The check does not
// read the clipboard back: it compares the platform's change counter.
package clipboard

import "errors"

// ErrUnavailable: this platform has no implementation.
var ErrUnavailable = errors.New("clipboard: secret clipboard is not available on this platform")

// Secret is text placed on the clipboard by WriteSecret.
type Secret struct {
	mark uint64 // the platform's change counter right after writing
}

// WriteSecret puts text on the clipboard, replacing what is there. The
// caller still owns text and may wipe it as soon as WriteSecret returns.
func WriteSecret(text []byte) (*Secret, error) {
	mark, err := writeSecret(text)
	if err != nil {
		return nil, err
	}
	return &Secret{mark: mark}, nil
}

// Changed reports whether something else has been put on the clipboard
// since the secret was written.
func (s *Secret) Changed() bool { return changeCount() != s.mark }

// Clear empties the clipboard if it still holds the secret, and reports
// whether it did. Calling it again is harmless.
func (s *Secret) Clear() (bool, error) { return clearIf(s.mark, nil) }

// Replace puts text on the clipboard in place of the secret if the
// clipboard still holds it, and reports whether it did. The text is marked
// like the secret.
//
// Prefer it to Clear when a program may sync the clipboard to another
// computer (remote desktop, a shared keyboard and mouse): such programs
// usually ignore the marks and copy the secret over, and most send only
// new text, so emptying the clipboard leaves the copy on the other side
// while new text replaces it.
func (s *Secret) Replace(text []byte) (bool, error) {
	if text == nil {
		text = []byte{}
	}
	return clearIf(s.mark, text)
}
