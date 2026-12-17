package ui

import (
	"embed"
	"io/fs"
)

//go:embed assets/*
var embedded embed.FS

func FileSystem() (fs.FS, error) {
	return fs.Sub(embedded, "assets")
}

func Asset(name string) ([]byte, error) {
	return embedded.ReadFile("assets/" + name)
}
