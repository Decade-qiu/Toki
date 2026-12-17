//go:build darwin && !cgo

package macos

import (
	"context"
	"errors"
)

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

func Run(Options) error {
	return errors.New("the Toki menu bar requires cgo; rebuild with CGO_ENABLED=1")
}

func GeminiDiagnostic() int { return 2 }

func Quit() {}

func ApplySettings(string, string, bool, string) {}

func SetTitle(string) {}
