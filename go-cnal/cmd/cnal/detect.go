package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"cnal/internal/app"
	"cnal/internal/keeper"
)

// exitDetect 未探测到门户（已认证/不在校园网/门户不返回劫持页）——与配置
// 错误分开，脚本可据此提示用户先退出登录再试。
const exitDetect = 6

// resolveDetectModes 处理 --fingerprint 与 --write 互斥：--write 优先。
// 抽成纯函数是为了让互斥提示能在不触网、不解析 flag 的环境里被测试。
func resolveDetectModes(write, fingerprint bool) (effectiveFingerprint bool, warn string) {
	if write && fingerprint {
		return false, "--fingerprint 与 --write 不可同时使用，已按 --write 处理"
	}
	return fingerprint, ""
}

// detectFingerprintReport 渲染 --fingerprint 报告：脱敏指纹 + 三行配置草稿。
// 抽成纯函数是为了钉住两件事：Location 必须脱敏、草稿绝不含账号密码。
func detectFingerprintReport(r app.DetectResult, cfg config) string {
	var b strings.Builder
	fmt.Fprintf(&b, "门户: %s\n", r.Base)
	if r.ServerHeader != "" {
		fmt.Fprintf(&b, "Server: %s\n", r.ServerHeader)
	}
	if r.LoginTitle != "" {
		fmt.Fprintf(&b, "登录页标题: %s\n", r.LoginTitle)
	}
	if r.LocationRaw != "" {
		fmt.Fprintf(&b, "Location: %s\n", app.RedactFingerprint(r.LocationRaw))
	}
	// 探测结果不带登录页正文，只能用 title+server 拼接当样本：能识别出
	// ac_portal/eportal/srun 特征就报族名，识别不出则明确报"未知"，不猜。
	sample := r.LoginTitle + " " + r.ServerHeader
	family := keeper.ProtocolFingerprint(sample).Family
	if family == "" || family == "unknown" {
		family = "未知"
	}
	fmt.Fprintf(&b, "协议族: %s\n", family)
	b.WriteString("配置草稿（核对后写入 config.ini）:\n")
	for _, line := range app.ConfigDraft(r.Base, cfg.LoginPath, cfg.LoginPage) {
		b.WriteString("  " + line + "\n")
	}
	return b.String()
}

// runDetectCmd 首跑门户探测（Python detect_portal / compat_check 向导路径同语义）：
// 未认证时公网请求被门户 302 劫持，Location 自报门户地址；再 GET 登录页验
// ac_portal/pwdLogin 指纹。全程无凭据 GET。
// --fingerprint 只打印脱敏指纹与配置草稿，不落盘；--write 仍写最小配置。
func runDetectCmd(args []string) int {
	fs := flag.NewFlagSet("detect", flag.ExitOnError)
	cfgPath := fs.String("config", "", "既存 ini（读取 campus_dns/probe_*；缺省用守护默认路径）")
	write := fs.Bool("write", false, "探测成功后写最小配置（仅当文件不存在）")
	fingerprint := fs.Bool("fingerprint", false, "输出脱敏指纹与配置草稿（只打印不写配置）")
	campusDNS := fs.String("campus-dns", "", "校园 DNS（覆盖 ini；门户域名解析用）")
	bindIP := fs.String("bind-ip", "", "物理源 v4 逃生口（空 = 自动发现）")
	timeout := fs.Int("timeout", 4, "单请求超时秒数")
	fs.Parse(args)

	fp, warn := resolveDetectModes(*write, *fingerprint)
	if warn != "" {
		fmt.Fprintln(os.Stderr, warn)
	}

	path := *cfgPath
	if path == "" {
		path = app.ConfigFilePath()
	}
	opt := app.DetectOptions{
		CampusDNS: *campusDNS,
		BindIP:    *bindIP,
		Timeout:   time.Duration(*timeout) * time.Second,
	}
	// 已有一份可用配置（含 Python 生成）时，复用其校园 DNS/锚点——异校的
	// 锚点与 DNS 是校事实，探测器不该拿通用默认去猜。
	var cfg config
	if c, err := loadConfig(path); err == nil {
		cfg = c
		if opt.CampusDNS == "" {
			opt.CampusDNS = cfg.CampusDNS
		}
		if opt.BindIP == "" {
			opt.BindIP = cfg.BindIP
		}
		opt.ProbeIPs = cfg.ProbeIPs
		opt.ProbePath = cfg.ProbePath
		opt.ProbeHost = cfg.ProbeHost
		opt.LoginPage = cfg.LoginPage
		opt.LoginPageMarks = cfg.LoginPageMarks // 异校登录页指纹（空 = 默认）
	}

	r, err := app.DetectPortalDetailed(opt)
	if err != nil {
		fmt.Println("探测失败:", err)
		fmt.Println("提示: 已登录时先退出登录/断开重连后重试；或手工在 ini 填 server（README 异校适配）。")
		return exitDetect
	}

	if fp {
		fmt.Print(detectFingerprintReport(r, cfg))
		return exitOK
	}

	fmt.Println("门户:", r.Base)
	if !*write {
		fmt.Printf("下一步: cnal detect --write 生成最小配置，或在 ini 写 server = %s\n", r.Base)
		return exitOK
	}
	if err := app.WriteStarterConfig(path, r.Base); err != nil {
		if errors.Is(err, os.ErrExist) {
			fmt.Println("配置已存在，未改动:", path)
			fmt.Println("如需更新 server，请手工编辑或使用面板设置。")
			return exitOK
		}
		fmt.Println("写配置失败:", err)
		return exitCfg
	}
	fmt.Println("已写入最小配置:", path)
	fmt.Println("下一步: 启动 cnalw（首次会打开面板填写账号密码；密码只进 Windows 凭据管理器）。")
	return exitOK
}
