package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cnal/internal/app"
)

// 配置包导出/导入：跨机器携带 ini 可携带键 + 历史账号密码。
// 包文件是明文密码，导出后必须提醒用户导入即删；读写两端都不打印密码。

func runExportCmd(args []string) int {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	cfgPath := fs.String("config", "", "守护 ini 路径")
	out := fs.String("out", "", "输出 JSON 路径（缺省 = ini 同目录 cnal-config.json）")
	force := fs.Bool("force", false, "覆盖已存在的输出文件")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(flagsFirst(args, fs)); err != nil {
		return exitCfg
	}
	if *cfgPath == "" {
		fmt.Fprintln(os.Stderr, "缺 --config")
		return exitCfg
	}
	path := *out
	if path == "" {
		path = filepath.Join(filepath.Dir(*cfgPath), "cnal-config.json")
	}
	if !*force {
		if _, err := os.Stat(path); err == nil {
			fmt.Fprintf(os.Stderr, "输出文件已存在: %s（用 --force 覆盖）\n", path)
			return exitCfg
		} else if !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(os.Stderr, "检查输出文件失败:", err)
			return exitCfg
		}
	}
	b, missingPass, err := app.ExportBundle(*cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "导出失败:", err)
		return exitCfg
	}
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "序列化失败:", err)
		return exitCfg
	}
	data = append(data, '\n')
	// 0600：明文密码只给当前用户读；已有文件 --force 覆盖时权限不变。
	if err := os.WriteFile(path, data, 0o600); err != nil {
		fmt.Fprintln(os.Stderr, "写配置包失败:", err)
		return exitCfg
	}
	fmt.Printf("已导出: %s（配置键 %d 项，账号 %d 个）\n", path, len(b.Config), len(b.Accounts))
	if len(missingPass) > 0 {
		fmt.Printf("未取到密码的账号: %s\n", strings.Join(missingPass, ", "))
	}
	fmt.Println("警告: 文件含明文密码，导入后立即删除。")
	return exitOK
}

func runImportCmd(args []string) int {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	cfgPath := fs.String("config", "", "守护 ini 路径")
	from := fs.String("from", "", "配置包 JSON 路径")
	dryRun := fs.Bool("dry-run", false, "只解析校验并打印摘要，不写文件、不存凭据")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(flagsFirst(args, fs)); err != nil {
		return exitCfg
	}
	if *cfgPath == "" || *from == "" {
		fmt.Fprintln(os.Stderr, "缺 --config 或 --from")
		return exitCfg
	}
	data, err := os.ReadFile(*from)
	if err != nil {
		fmt.Fprintln(os.Stderr, "读配置包失败:", err)
		return exitCfg
	}
	if *dryRun {
		_, summary, err := app.ValidateBundle(data)
		if err != nil {
			fmt.Fprintln(os.Stderr, "校验失败:", err)
			return exitCfg
		}
		fmt.Println("校验通过（dry-run，未写入）。摘要:")
		fmt.Println(summary.String())
		return exitOK
	}
	summary, err := app.ImportBundle(*cfgPath, data)
	if err != nil {
		fmt.Fprintln(os.Stderr, "导入失败:", err)
		return exitCfg
	}
	fmt.Println("导入完成。摘要:")
	fmt.Println(summary.String())
	fmt.Println("提醒: 配置包含明文密码，请立即删除源文件。")
	return exitOK
}
