package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"log/slog"

	"github.com/mawtemail/mawtemail/internal/config"
)

// backupCmd 执行完整备份:pg_dump 数据库 + tar 打包 Maildir。
//
//	mawtctl -config config.yaml backup --out <目录>
func backupCmd(ctx context.Context, cfg *config.Config, args []string) {
	sub := flag.NewFlagSet("backup", flag.ExitOnError)
	out := sub.String("out", "backups", "备份输出目录")
	_ = sub.Parse(args)

	stamp := time.Now().Format("20060102-150405")
	if err := os.MkdirAll(*out, 0o750); err != nil {
		slog.Error("创建输出目录失败", "error", err)
		os.Exit(1)
	}

	// 1. 数据库:pg_dump(需本机可执行 pg_dump)
	sqlFile := filepath.Join(*out, "db-"+stamp+".sql")
	if err := dumpDatabase(cfg.Database.DSN, sqlFile); err != nil {
		slog.Error("数据库备份失败", "error", err)
		os.Exit(1)
	}
	fmt.Printf("数据库已备份: %s\n", sqlFile)

	// 2. Maildir:tar.gz 打包
	maildir := cfg.Storage.MaildirPath
	mdFile := filepath.Join(*out, "maildir-"+stamp+".tar.gz")
	if err := tarMaildir(maildir, mdFile); err != nil {
		slog.Error("邮件存储备份失败", "error", err)
		os.Exit(1)
	}
	fmt.Printf("邮件存储已备份: %s\n", mdFile)

	// 3. 清单
	manifest := filepath.Join(*out, "backup-manifest-"+stamp+".txt")
	entries := []string{sqlFile, mdFile}
	lines := []string{
		"MawtEmail Backup",
		"Time: " + time.Now().Format(time.RFC3339),
		"",
	}
	for _, f := range entries {
		if fi, err := os.Stat(f); err == nil {
			lines = append(lines, fmt.Sprintf("%s\t%d bytes\t%s", fi.Name(), fi.Size(), f))
		}
	}
	if err := os.WriteFile(manifest, []byte(strings.Join(lines, "\n")+"\n"), 0o640); err != nil {
		slog.Error("写清单失败", "error", err)
		os.Exit(1)
	}
	fmt.Printf("备份清单: %s\n", manifest)
	fmt.Println("恢复步骤: psql 执行 db-*.sql,maildir-*.tar.gz 解包到 maildir 目录。")
}

// dumpDatabase 调用 pg_dump 备份数据库(URL DSN 解析为命令行参数)。
func dumpDatabase(dsn, outFile string) error {
	u, err := url.Parse(dsn)
	if err != nil {
		return fmt.Errorf("解析 DSN: %w", err)
	}
	args := []string{"--no-owner", "--no-privileges"}
	if u.User != nil {
		args = append(args, "--username="+u.User.Username())
	}
	args = append(args, "--dbname="+strings.TrimPrefix(u.Path, "/"))
	if h := u.Host; h != "" {
		args = append(args, "--host="+h)
	}
	out, err := os.Create(outFile)
	if err != nil {
		return err
	}
	defer out.Close()

	cmd := exec.Command("pg_dump", args...)
	if pw, ok := u.User.Password(); ok {
		cmd.Env = append(os.Environ(), "PGPASSWORD="+pw)
	}
	cmd.Stdout = out
	var errBuf strings.Builder
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("pg_dump 执行失败(请确认已安装 PostgreSQL 客户端): %w; %s", err, strings.TrimSpace(errBuf.String()))
	}
	return nil
}

// tarMaildir 把 Maildir 目录打包为 tar.gz(保留相对路径)。
func tarMaildir(dir, outFile string) error {
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("Maildir 目录不存在: %w", err)
	}
	f, err := os.Create(outFile)
	if err != nil {
		return err
	}
	defer f.Close()

	gz := gzip.NewWriter(f)
	defer gz.Close()
	tw := tar.NewWriter(gz)
	defer tw.Close()

	base := filepath.Base(dir)
	return filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		name := base
		if rel != "." {
			name = base + "/" + filepath.ToSlash(rel)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		hdr.Name = name
		if d.IsDir() {
			return tw.WriteHeader(hdr)
		}
		if !info.Mode().IsRegular() {
			return nil // 跳过符号链接等特殊文件
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		src, err := os.Open(path)
		if err != nil {
			return err
		}
		defer src.Close()
		_, err = io.Copy(tw, src)
		return err
	})
}
