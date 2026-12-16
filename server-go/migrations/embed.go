// Package migrations 内嵌建表脚本。文件与原 Flyway 脚本逐字节一致，校验和才能对上。
package migrations

import "embed"

//go:embed system/*.sql doc/*.sql
var FS embed.FS