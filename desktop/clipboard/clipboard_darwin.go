//go:build darwin && cgo

// Status: implemented, not yet tested on real hardware.

package clipboard

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework Foundation
#include <stdlib.h>
#import <AppKit/AppKit.h>

// Writes UTF-8 text marked as concealed and transient (see nspasteboard.org)
// and returns the change count after writing, or -1.
static long cb_write(const void *text, int n) {
	NSPasteboard *pb = [NSPasteboard generalPasteboard];
	NSString *s = [[NSString alloc] initWithBytes:text length:n encoding:NSUTF8StringEncoding];
	if (s == nil) {
		return -1;
	}
	[pb clearContents];
	[pb declareTypes:@[NSPasteboardTypeString, @"org.nspasteboard.ConcealedType", @"org.nspasteboard.TransientType"] owner:nil];
	[pb setData:[NSData data] forType:@"org.nspasteboard.ConcealedType"];
	[pb setData:[NSData data] forType:@"org.nspasteboard.TransientType"];
	if (![pb setString:s forType:NSPasteboardTypeString]) {
		[pb clearContents];
		return -1;
	}
	return (long)[pb changeCount];
}

static long cb_count(void) { return (long)[[NSPasteboard generalPasteboard] changeCount]; }

// Clears the pasteboard if its change count is still mark, then writes
// text (if not NULL) marked like a secret; returns 1 if it cleared.
static int cb_clear_if(long mark, const void *text, int n) {
	NSPasteboard *pb = [NSPasteboard generalPasteboard];
	if ([pb changeCount] != mark) {
		return 0;
	}
	[pb clearContents];
	if (text != NULL) {
		cb_write(text, n);
	}
	return 1;
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

func changeCount() uint64 { return uint64(C.cb_count()) }

func writeSecret(text []byte) (uint64, error) {
	if len(text) == 0 {
		text = []byte{}
	}
	p := C.CBytes(text)
	defer func() {
		clear(unsafe.Slice((*byte)(p), len(text)))
		C.free(p)
	}()
	n := C.cb_write(p, C.int(len(text)))
	if n < 0 {
		return 0, errors.New("clipboard: cannot write to the pasteboard")
	}
	return uint64(n), nil
}

func clearIf(mark uint64, replace []byte) (bool, error) {
	if replace == nil {
		return C.cb_clear_if(C.long(mark), nil, 0) == 1, nil
	}
	p := C.CBytes(replace)
	defer C.free(p)
	return C.cb_clear_if(C.long(mark), p, C.int(len(replace))) == 1, nil
}
