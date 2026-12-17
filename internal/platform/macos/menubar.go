//go:build darwin && cgo

package macos

import (
	"context"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

func init() {
	// AppKit's event loop must run on the initial OS thread.
	runtime.LockOSThread()
}

type Options struct {
	PopoverURL    string
	CookieName    string
	CookieValue   string
	IconSource    []byte
	SurfaceMode   string
	HotkeyEnabled bool
	Hotkey        string
	Title         func() string
	ShowOnLaunch  bool
	Refresh       func(context.Context) error
	OnQuit        func()
}

func Run(options Options) error {
	var refreshing atomic.Bool
	ready := make(chan struct{}, 1)
	refreshRequests := make(chan struct{}, 1)
	done := make(chan struct{})
	var exitOnce sync.Once
	onExit := func() {
		exitOnce.Do(func() {
			close(done)
			nativePopoverInstallStatusClickFallback("")
			nativePopoverConfigure("", "")
			nativePopoverShutdown()
			if options.OnQuit != nil {
				options.OnQuit()
			}
		})
	}
	setNativeMenubarCallbacks(func() { ready <- struct{}{} }, func() {
		select {
		case refreshRequests <- struct{}{}:
		default:
		}
	}, onExit)
	defer setNativeMenubarCallbacks(nil, nil, nil)

	title := ""
	if options.Title != nil {
		title = options.Title()
	}
	icon := options.IconSource
	if title == "" && len(icon) == 0 {
		title = "Toki"
	}

	go func() {
		select {
		case <-ready:
		case <-done:
			return
		}
		if nativePopoverSupported() {
			nativePopoverConfigure(options.CookieName, options.CookieValue)
			ApplySettings(options.PopoverURL, options.SurfaceMode, options.HotkeyEnabled, options.Hotkey)
			if options.SurfaceMode != "desktop_floating" {
				nativePopoverPrewarm(options.PopoverURL)
			}
			nativePopoverInstallStatusClickFallback(options.PopoverURL)
			if options.ShowOnLaunch {
				nativePopoverShow(options.PopoverURL)
			}
		}

		titleTicker := time.NewTicker(time.Minute)
		defer titleTicker.Stop()
		for {
			select {
			case <-done:
				return
			case <-refreshRequests:
				if options.Refresh == nil || !refreshing.CompareAndSwap(false, true) {
					continue
				}
				nativeMenubarSetRefreshing(true)
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
					_ = options.Refresh(ctx)
					cancel()
					refreshing.Store(false)
					nativeMenubarSetRefreshing(false)
					if options.Title != nil {
						SetTitle(options.Title())
					}
				}()
			case <-titleTicker.C:
				if options.Title != nil {
					SetTitle(options.Title())
				}
			}
		}
	}()

	nativeMenubarRun(icon, title, options.PopoverURL)
	onExit()
	return nil
}

func Quit() {
	nativeMenubarQuit()
}

func SetTitle(title string) {
	nativeMenubarSetTitle(title)
}

func ApplySettings(popoverURL, surfaceMode string, hotkeyEnabled bool, hotkey string) {
	if !nativePopoverSupported() {
		return
	}
	if surfaceMode != "desktop_floating" {
		surfaceMode = "popover"
	}
	nativePopoverSetSurfaceMode(surfaceMode, popoverURL)
	spec, ok := parseHotkey(hotkey)
	if !hotkeyEnabled || !ok {
		nativePopoverConfigureHotkey("", 0, 0)
		return
	}
	nativePopoverConfigureHotkey(popoverURL, spec.keyCode, spec.modifiers)
}

type hotkeySpec struct {
	keyCode   uint32
	modifiers uint32
}

var hotkeyKeyCodes = map[string]uint32{
	"A": 0, "S": 1, "D": 2, "F": 3, "H": 4, "G": 5, "Z": 6, "X": 7, "C": 8, "V": 9,
	"B": 11, "Q": 12, "W": 13, "E": 14, "R": 15, "Y": 16, "T": 17, "1": 18, "2": 19,
	"3": 20, "4": 21, "6": 22, "5": 23, "=": 24, "9": 25, "7": 26, "-": 27,
	"8": 28, "0": 29, "]": 30, "O": 31, "U": 32, "[": 33, "I": 34, "P": 35,
	"L": 37, "J": 38, "'": 39, "K": 40, ";": 41, "\\": 42, ",": 43, "/": 44,
	"N": 45, "M": 46, ".": 47, "`": 50, "SPACE": 49, "ESC": 53, "ESCAPE": 53,
	"RETURN": 36, "ENTER": 36, "TAB": 48, "BACKSPACE": 51, "DELETE": 51,
	"F1": 122, "F2": 120, "F3": 99, "F4": 118, "F5": 96, "F6": 97, "F7": 98,
	"F8": 100, "F9": 101, "F10": 109, "F11": 103, "F12": 111,
}

func parseHotkey(raw string) (hotkeySpec, bool) {
	parts := strings.Split(strings.ReplaceAll(strings.TrimSpace(raw), " ", ""), "+")
	if len(parts) < 2 {
		return hotkeySpec{}, false
	}
	key := strings.ToUpper(parts[len(parts)-1])
	keyCode, ok := hotkeyKeyCodes[key]
	if !ok {
		return hotkeySpec{}, false
	}
	var modifiers uint32
	for _, part := range parts[:len(parts)-1] {
		switch strings.ToUpper(part) {
		case "CMD", "COMMAND", "META":
			modifiers |= 1 << 8
		case "SHIFT":
			modifiers |= 1 << 9
		case "OPT", "OPTION", "ALT":
			modifiers |= 1 << 11
		case "CTRL", "CONTROL":
			modifiers |= 1 << 12
		default:
			return hotkeySpec{}, false
		}
	}
	return hotkeySpec{keyCode: keyCode, modifiers: modifiers}, modifiers != 0
}
