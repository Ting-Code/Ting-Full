package store

import (
	"context"
	"database/sql"
	"fmt"
	"hash/crc32"
	"io/fs"
	"log/slog"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"ting/server/internal/config"
)

// migrationSet 对应原来一个服务的 Flyway 历史表：system 用默认表，doc 用 flyway_doc_history。
type migrationSet struct {
	dir   string
	table string
}

var migrationSets = []migrationSet{
	{dir: "system", table: "flyway_schema_history"},
	{dir: "doc", table: "flyway_doc_history"},
}

type migration struct {
	version  []int
	raw      string
	desc     string
	script   string
	sql      string
	checksum int32
}

// Migrate 按 Flyway 的历史表格式执行未执行过的脚本。已由 Java 版 Flyway 建好的库会跳过已执行的版本，
// 反过来 Go 写入的历史也能被 Flyway 识别（校验和算法一致）。多实例同时启动时用 GET_LOCK 串行。
func Migrate(ctx context.Context, c config.DB, files fs.FS) error {
	db, err := sql.Open("mysql", DSN(c, time.UTC, true))
	if err != nil {
		return err
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	var locked sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK('ting_schema_migrate', 120)").Scan(&locked); err != nil {
		return err
	}
	if locked.Int64 != 1 {
		return fmt.Errorf("拿不到迁移锁")
	}
	defer conn.ExecContext(context.WithoutCancel(ctx), "SELECT RELEASE_LOCK('ting_schema_migrate')")

	for _, set := range migrationSets {
		if err := migrateSet(ctx, conn, files, set, c.User); err != nil {
			return err
		}
	}
	return nil
}

func migrateSet(ctx context.Context, conn *sql.Conn, files fs.FS, set migrationSet, user string) error {
	if _, err := conn.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS `"+set.table+"` ("+
		"`installed_rank` INT NOT NULL, `version` VARCHAR(50) NULL, `description` VARCHAR(200) NOT NULL,"+
		"`type` VARCHAR(20) NOT NULL, `script` VARCHAR(1000) NOT NULL, `checksum` INT NULL,"+
		"`installed_by` VARCHAR(100) NOT NULL, `installed_on` TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,"+
		"`execution_time` INT NOT NULL, `success` TINYINT(1) NOT NULL, PRIMARY KEY (`installed_rank`),"+
		"KEY `"+set.table+"_s_idx` (`success`)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4"); err != nil {
		return err
	}

	applied := map[string]sql.NullInt32{}
	var maxRank int
	rows, err := conn.QueryContext(ctx, "SELECT installed_rank, version, checksum, success FROM `"+set.table+"`")
	if err != nil {
		return err
	}
	for rows.Next() {
		var rank int
		var version sql.NullString
		var checksum sql.NullInt32
		var success bool
		if err := rows.Scan(&rank, &version, &checksum, &success); err != nil {
			rows.Close()
			return err
		}
		maxRank = max(maxRank, rank)
		if !success {
			rows.Close()
			return fmt.Errorf("%s 有失败的迁移（rank=%d），修复后删除该行再启动", set.table, rank)
		}
		if version.Valid {
			applied[version.String] = checksum
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	list, err := loadMigrations(files, set.dir)
	if err != nil {
		return err
	}
	for _, m := range list {
		if sum, ok := applied[m.raw]; ok {
			if sum.Valid && sum.Int32 != m.checksum {
				slog.Warn("迁移脚本校验和与历史不一致", "table", set.table, "script", m.script,
					"history", sum.Int32, "file", m.checksum)
			}
			continue
		}
		start := time.Now()
		slog.Info("执行迁移", "table", set.table, "script", m.script)
		if _, err := conn.ExecContext(ctx, m.sql); err != nil {
			return fmt.Errorf("迁移 %s/%s 失败: %w", set.dir, m.script, err)
		}
		maxRank++
		if _, err := conn.ExecContext(ctx, "INSERT INTO `"+set.table+"` (installed_rank, version, description, type, script,"+
			" checksum, installed_by, execution_time, success) VALUES (?, ?, ?, 'SQL', ?, ?, ?, ?, 1)",
			maxRank, m.raw, m.desc, m.script, m.checksum, user, time.Since(start).Milliseconds()); err != nil {
			return err
		}
	}
	return nil
}

func loadMigrations(files fs.FS, dir string) ([]migration, error) {
	entries, err := fs.ReadDir(files, dir)
	if err != nil {
		return nil, err
	}
	var list []migration
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasPrefix(name, "V") || !strings.HasSuffix(name, ".sql") {
			continue
		}
		raw, desc, ok := strings.Cut(strings.TrimSuffix(name[1:], ".sql"), "__")
		if !ok {
			return nil, fmt.Errorf("迁移文件名不合规: %s", name)
		}
		var version []int
		for _, part := range strings.Split(raw, ".") {
			n, err := strconv.Atoi(part)
			if err != nil {
				return nil, fmt.Errorf("迁移文件版本不合规: %s", name)
			}
			version = append(version, n)
		}
		body, err := fs.ReadFile(files, path.Join(dir, name))
		if err != nil {
			return nil, err
		}
		list = append(list, migration{
			version:  version,
			raw:      raw,
			desc:     strings.ReplaceAll(desc, "_", " "),
			script:   name,
			sql:      string(body),
			checksum: flywayChecksum(body),
		})
	}
	slices.SortFunc(list, func(a, b migration) int { return slices.Compare(a.version, b.version) })
	return list, nil
}

// flywayChecksum 与 Flyway 一致：去掉 BOM，逐行（不含换行符）累加 CRC32，按有符号 int 存。
func flywayChecksum(b []byte) int32 {
	b = []byte(strings.TrimPrefix(string(b), "\ufeff"))
	h := crc32.NewIEEE()
	start := 0
	for i, c := range b {
		if c == '\n' || c == '\r' {
			h.Write(b[start:i])
			start = i + 1
		}
	}
	h.Write(b[start:])
	return int32(h.Sum32())
}