//go:build darwin && cgo

package macos

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -fmodules
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#include <stdlib.h>
#include "popover_darwin.h"
*/
import "C"

import "unsafe"

//export decadePopoverNavigationDidFinish
func decadePopoverNavigationDidFinish() {}

//export decadePopoverDidPaintFirstFrame
func decadePopoverDidPaintFirstFrame() {}

func nativePopoverConfigure(cookieName, cookieValue string) {
	name := C.CString(cookieName)
	value := C.CString(cookieValue)
	defer C.free(unsafe.Pointer(name))
	defer C.free(unsafe.Pointer(value))
	C.decadePopoverConfigure(name, value)
}

func nativePopoverShow(url string) {
	value := C.CString(url)
	defer C.free(unsafe.Pointer(value))
	C.decadePopoverShow(value)
}

func nativePopoverPrewarm(url string) {
	value := C.CString(url)
	defer C.free(unsafe.Pointer(value))
	C.decadePopoverPrewarm(value)
}

func nativePopoverSetSurfaceMode(mode, url string) {
	modeValue := C.CString(mode)
	urlValue := C.CString(url)
	defer C.free(unsafe.Pointer(modeValue))
	defer C.free(unsafe.Pointer(urlValue))
	C.decadePopoverSetSurfaceMode(modeValue, urlValue)
}

func nativePopoverInstallStatusClickFallback(url string) {
	value := C.CString(url)
	defer C.free(unsafe.Pointer(value))
	C.decadePopoverInstallStatusClickFallback(value)
}

func nativePopoverConfigureHotkey(url string, keyCode, modifiers uint32) {
	value := C.CString(url)
	defer C.free(unsafe.Pointer(value))
	C.decadePopoverConfigureHotKey(value, C.uint(keyCode), C.uint(modifiers))
}

func nativePopoverShutdown() {
	C.decadePopoverShutdown()
}

func nativePopoverSupported() bool {
	return C.decadePopoverIsSupported() != 0
}
