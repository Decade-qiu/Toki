//go:build darwin && cgo

package macos

/*
#include <stdlib.h>
#include "statusitem_darwin.h"
*/
import "C"

import (
	"sync"
	"unsafe"
)

var nativeMenubarCallbacks struct {
	sync.RWMutex
	ready   func()
	refresh func()
	exit    func()
}

func setNativeMenubarCallbacks(ready, refresh, exit func()) {
	nativeMenubarCallbacks.Lock()
	nativeMenubarCallbacks.ready = ready
	nativeMenubarCallbacks.refresh = refresh
	nativeMenubarCallbacks.exit = exit
	nativeMenubarCallbacks.Unlock()
}

//export decadeMenubarWillTerminate
func decadeMenubarWillTerminate() {
	nativeMenubarCallbacks.RLock()
	callback := nativeMenubarCallbacks.exit
	nativeMenubarCallbacks.RUnlock()
	if callback != nil {
		callback()
	}
}

//export decadeMenubarReady
func decadeMenubarReady() {
	nativeMenubarCallbacks.RLock()
	callback := nativeMenubarCallbacks.ready
	nativeMenubarCallbacks.RUnlock()
	if callback != nil {
		callback()
	}
}

//export decadeMenubarRefreshRequested
func decadeMenubarRefreshRequested() {
	nativeMenubarCallbacks.RLock()
	callback := nativeMenubarCallbacks.refresh
	nativeMenubarCallbacks.RUnlock()
	if callback != nil {
		callback()
	}
}

func nativeMenubarRun(icon []byte, title, url string) {
	var data unsafe.Pointer
	if len(icon) > 0 {
		data = C.CBytes(icon)
		defer C.free(data)
	}
	titleValue, urlValue := C.CString(title), C.CString(url)
	defer C.free(unsafe.Pointer(titleValue))
	defer C.free(unsafe.Pointer(urlValue))
	C.decadeMenubarRun(data, C.size_t(len(icon)), titleValue, urlValue)
}

func GeminiDiagnostic() int { return int(C.decadeGeminiDiagnostic()) }

func nativeMenubarQuit() {
	C.decadeMenubarQuit()
}

func nativeMenubarSetTitle(title string) {
	value := C.CString(title)
	defer C.free(unsafe.Pointer(value))
	C.decadeMenubarSetTitle(value)
}

func nativeMenubarSetRefreshing(refreshing bool) {
	var value C.int
	if refreshing {
		value = 1
	}
	C.decadeMenubarSetRefreshing(value)
}
