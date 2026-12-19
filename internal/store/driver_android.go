package store

// Android 的应用沙箱禁止部分旧 Linux 系统调用（如 x86_64 的 lstat）。
// 通过 NDK 的 libc 访问文件，SQLite 随包编译，构建时启用 sqlite_fts5。
import _ "github.com/mattn/go-sqlite3"

const (
	sqliteDriver   = "sqlite3"
	sqliteOptions  = "_journal_mode=WAL&_synchronous=FULL&_foreign_keys=on&_busy_timeout=5000"
	sqliteReadOnly = "&_query_only=true"
)
