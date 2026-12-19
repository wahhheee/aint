//go:build !android

package store

import _ "modernc.org/sqlite"

const (
	sqliteDriver   = "sqlite"
	sqliteOptions  = "_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	sqliteReadOnly = "&_pragma=query_only(1)"
)
