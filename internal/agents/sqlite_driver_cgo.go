//go:build !nosqlite

package agents

import _ "github.com/mattn/go-sqlite3"

const sqliteDriver = "sqlite3"
