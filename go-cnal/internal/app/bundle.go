package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"cnal/internal/keeper"
)

// 配置包（v1）：把 ini 的可携带键与历史账号密码一次性搬到另一台机器。
// 密码只在包文件里以明文出现，因此导出端必须提示用户导入后立即删除；
// 读写两端都不打印、不记日志，错误文案也不得带密码。
//
// 不携带的键（username 由 current 表达；bind_ip/strict_interface_bind/
// net_mode/clash_* 是本机物理栈与回环控制器设置；hijack_marks 是探测指纹）：
// 跨机器照搬会让新机绑到不存在的接口或错误的选路模式。

const (
	bundleKind      = "cnal-config"
	bundleSchemaV1  = 1
	bundleSchemaOld = 0 // 旧 import-credentials.json：无 kind，只有 accounts
)

// Bundle 配置包顶层结构（JSON 键名即契约；v1 值全是字符串）。
type Bundle struct {
	Schema     int               `json:"schema"`
	Kind       string            `json:"kind"`
	ExportedAt string            `json:"exported_at"`
	Current    string            `json:"current"`
	Config     map[string]string `json:"config"`
	Accounts   []BundleAccount   `json:"accounts"`
}

// BundleAccount 历史账号；Pass 是明文，仅存在于配置包与凭据库中。
type BundleAccount struct {
	User   string `json:"user"`
	Pass   string `json:"pass"`
	Server string `json:"server"`
}

// BundleSummary 导入摘要（不含任何密码，可直接回显给 CLI / 安卓）。
type BundleSummary struct {
	ConfigKeys int
	Accounts   int
	Current    string
	Ignored    []string
}

func (s BundleSummary) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "配置键: %d 项\n", s.ConfigKeys)
	fmt.Fprintf(&b, "账号: %d 个\n", s.Accounts)
	fmt.Fprintf(&b, "当前账号: %s\n", blankOr(s.Current, "（未指定）"))
	if len(s.Ignored) > 0 {
		fmt.Fprintf(&b, "忽略的未知键: %s\n", strings.Join(s.Ignored, ", "))
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func blankOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

// bundleConfigKeys v1 可携带键，键名即 ini 键名。
var bundleConfigKeys = []string{
	"server", "login_path", "login_page", "flux_path", "campus_dns",
	"probe_ips", "probe_host", "probe_path", "user_agent", "dual_stack",
	"v6_peer", "peer_opr", "peer_path", "ssl_verify", "interval",
	"probe_timeout", "login_timeout", "portal_down_wait", "reject_backoff",
	"transient_backoff", "free_windows", "auto_reconnect", "multi_channel",
	"auto_account_correct", "login_form", "success_marks", "negative_marks",
	"transient_marks", "freeze_marks", "login_page_marks",
}

var bundleKnownKeys = func() map[string]bool {
	m := make(map[string]bool, len(bundleConfigKeys))
	for _, k := range bundleConfigKeys {
		m[k] = true
	}
	return m
}()

// bundlePlainKeeperKeys 这四个键不在 updateIniFields 的白名单里（包1 的
// portal 白名单没有它们），但守护确实从 ini 读。走 updateIniSection("keeper")
// 补写，避免导出→导入后 dual_stack/v6_peer 等配置静默丢失。
var bundlePlainKeeperKeys = map[string]bool{
	"dual_stack": true, "v6_peer": true, "peer_opr": true, "peer_path": true,
}

var bundleBoolKeys = []string{"dual_stack", "auto_reconnect", "multi_channel", "auto_account_correct"}

// bundleSeconds 秒数统一按十进制字符串，避免 int() 截断配置里的小数间隔。
func bundleSeconds(d time.Duration) string {
	return strconv.FormatFloat(d.Seconds(), 'f', -1, 64)
}

// ExportBundle 从守护 ini + 历史账号导出配置包。missingPass 列出未取到密码的
// 账号名（绝不带密码）；取不到密码不致命，包里该账号的 pass 留空。
func ExportBundle(cfgPath string) (Bundle, []string, error) {
	cfg, err := loadDaemonConfig(cfgPath)
	if err != nil {
		return Bundle{}, nil, fmt.Errorf("读配置失败: %w", err)
	}
	b := Bundle{
		Schema:     bundleSchemaV1,
		Kind:       bundleKind,
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		Current:    cfg.Username,
		// 配置字段→字符串只在这里映射一次，不重抄默认值：空值交给导入端
		// loadDaemonConfig 按既有缺省规则补齐，避免两处默认值漂移。
		Config: map[string]string{
			"server":               cfg.Server,
			"login_path":           cfg.LoginPath,
			"login_page":           cfg.LoginPage,
			"flux_path":            cfg.FluxPath,
			"campus_dns":           cfg.CampusDNS,
			"probe_ips":            strings.Join(cfg.ProbeIPs, ","),
			"probe_host":           cfg.ProbeHost,
			"probe_path":           cfg.ProbePath,
			"user_agent":           cfg.UserAgent,
			"dual_stack":           strconv.FormatBool(cfg.DualStack),
			"v6_peer":              cfg.V6Peer,
			"peer_opr":             cfg.PeerOpr,
			"peer_path":            cfg.PeerPath,
			"ssl_verify":           strconv.FormatBool(cfg.SSLVerify),
			"interval":             bundleSeconds(cfg.Interval),
			"probe_timeout":        bundleSeconds(cfg.ProbeTimeout),
			"login_timeout":        bundleSeconds(cfg.LoginTimeout),
			"portal_down_wait":     bundleSeconds(cfg.PortalDownWait),
			"reject_backoff":       bundleSeconds(cfg.RejectBackoff),
			"transient_backoff":    bundleSeconds(cfg.TransientBackoff),
			"free_windows":         cfg.FreeWindows,
			"auto_reconnect":       strconv.FormatBool(cfg.AutoReconnect),
			"multi_channel":        strconv.FormatBool(cfg.MultiChannel),
			"auto_account_correct": strconv.FormatBool(cfg.AutoAccountCorrect),
			"login_form":           cfg.LoginForm.Template(),
			"success_marks":        strings.Join(cfg.Response.Success, ","),
			"negative_marks":       strings.Join(cfg.Response.Negative, ","),
			"transient_marks":      strings.Join(cfg.Response.Transient, ","),
			"freeze_marks":         strings.Join(cfg.Response.Freeze, ","),
			"login_page_marks":     strings.Join(cfg.LoginPageMarks, ","),
		},
	}
	var missingPass []string
	src := credentialSource()
	for _, a := range ListAccounts(cfgPath) {
		pass, err := src.Load(a.Username)
		if err != nil || pass == "" {
			missingPass = append(missingPass, a.Username)
		}
		b.Accounts = append(b.Accounts, BundleAccount{User: a.Username, Pass: pass, Server: a.Server})
	}
	return b, missingPass, nil
}

// ValidateBundle 只解析并全量校验配置包，不写文件、不碰凭据。CLI 的
// --dry-run 与 ImportBundle 共用这一闸，避免两处校验口径漂移。
func ValidateBundle(data []byte) (Bundle, BundleSummary, error) {
	var b Bundle
	if err := json.Unmarshal(data, &b); err != nil {
		return b, BundleSummary{}, fmt.Errorf("配置包 JSON 非法: %w", err)
	}
	summary := BundleSummary{Current: b.Current}
	if b.Kind == "" {
		// 旧 import-credentials.json：无 kind、只有 accounts。按账号-only
		// 处理，config 字段即使存在也不写，保持旧工具产出的文件继续可用。
		if len(b.Accounts) == 0 {
			return b, summary, errors.New("配置包无 kind 也无 accounts，无法识别")
		}
		b.Schema = bundleSchemaOld
		if err := validateBundleAccounts(b.Accounts); err != nil {
			return b, summary, err
		}
		summary.Accounts = len(b.Accounts)
		return b, summary, nil
	}
	if b.Kind != bundleKind {
		return b, summary, fmt.Errorf("未知配置包类型 %q（只支持 %s）", b.Kind, bundleKind)
	}
	if b.Schema != bundleSchemaV1 {
		return b, summary, fmt.Errorf("不支持的配置包 schema %d（只支持 %d）", b.Schema, bundleSchemaV1)
	}
	if err := validateBundleCurrent(b.Current); err != nil {
		return b, summary, err
	}
	if err := validateBundleConfig(b.Config); err != nil {
		return b, summary, err
	}
	if err := validateBundleAccounts(b.Accounts); err != nil {
		return b, summary, err
	}
	var known []string
	for k := range b.Config {
		if !bundleKnownKeys[k] {
			summary.Ignored = append(summary.Ignored, k)
			continue
		}
		known = append(known, k)
	}
	sort.Strings(summary.Ignored) // 摘要稳定：map 遍历顺序不能影响输出
	summary.ConfigKeys = len(known)
	summary.Accounts = len(b.Accounts)
	return b, summary, nil
}

// validateBundleConfig 整批校验在任何写入之前完成。数值范围/布尔/表单/
// 路径/词表交给 validateAdvancedConfig（它内部复用 protocol.ParseForm），
// 这里只补它没覆盖的键：server、本机选路开关、免认证时段。
func validateBundleConfig(values map[string]string) error {
	if values == nil {
		values = map[string]string{}
	}
	for k, v := range values {
		if strings.ContainsAny(k, "\r\n") || strings.ContainsAny(v, "\r\n") {
			return fmt.Errorf("配置值 %s 含换行，拒绝导入", k)
		}
	}
	if values["server"] == "" {
		return errors.New("配置包缺少 server")
	}
	u, err := url.Parse(values["server"])
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("server 必须是合法的 http(s) 地址，实际 %q", values["server"])
	}
	// validateAdvancedConfig 只认自己表里的键：未知键留给前向兼容，不在这里判非法。
	adv := map[string]string{}
	for k, v := range values {
		if advancedKeeperKeys[k].hi > 0 || advancedTextKeys[k] || advancedResponseKeys[k] {
			adv[k] = v
		}
	}
	if err := validateAdvancedConfig(adv); err != nil {
		return err
	}
	for _, k := range bundleBoolKeys {
		if v, ok := values[k]; ok {
			if _, err := parseConfigBool(k, v); err != nil {
				return err
			}
		}
	}
	return keeper.ValidateFreeWindows(values["free_windows"])
}

func validateBundleCurrent(current string) error {
	if strings.ContainsAny(current, "\r\n|=") {
		return errors.New("current 含换行或 ini 分隔符，拒绝导入")
	}
	return nil
}

func validateBundleAccounts(accounts []BundleAccount) error {
	for _, a := range accounts {
		// user/server 会进 [accounts] 段的 "序号 = user|server"：分隔符与
		// 换行必须挡住，否则一次导入就能往 ini 里注入任意键/节。
		if strings.ContainsAny(a.User, "\r\n|=") {
			return fmt.Errorf("账号 %q 含换行或 ini 分隔符，拒绝导入", a.User)
		}
		if strings.ContainsAny(a.Server, "\r\n|=") {
			return fmt.Errorf("账号 %s 的 server 含换行或 ini 分隔符，拒绝导入", a.User)
		}
		if a.User == "" {
			return errors.New("配置包含空账号名，拒绝导入")
		}
	}
	return nil
}

// ImportBundle 解析 → 全量校验 → 写 ini → 存凭据 → 记历史账号 → 设 current。
// 凭据保存失败时配置已经落盘，错误文案必须说明这个半写状态（但绝不透露密码）。
func ImportBundle(cfgPath string, data []byte) (BundleSummary, error) {
	b, summary, err := ValidateBundle(data)
	if err != nil {
		return summary, err
	}
	// cfgPathCached 是 updateIniFields / updateIniSection 的写入目标；CLI 与
	// 安卓进程里它平时指向守护配置，导入完必须还原，否则后续面板改错文件。
	oldPath := cfgPathCached
	cfgPathCached = cfgPath
	defer func() { cfgPathCached = oldPath }()

	if b.Schema == bundleSchemaV1 {
		common := map[string]string{}
		response := map[string]string{}
		plain := map[string]string{}
		for k, v := range b.Config {
			switch {
			case !bundleKnownKeys[k]:
				continue // 前向兼容：未来版本的键记进摘要，不写 ini
			case advancedResponseKeys[k]:
				response[k] = v
			case bundlePlainKeeperKeys[k]:
				plain[k] = v
			default:
				common[k] = v
			}
		}
		if b.Current != "" {
			common["username"] = b.Current
		}
		if len(common) > 0 {
			if err := updateIniFields(common); err != nil {
				return summary, fmt.Errorf("写配置失败: %w", err)
			}
		}
		if len(response) > 0 {
			if err := updateIniSection("response", response); err != nil {
				return summary, fmt.Errorf("写响应词表失败: %w", err)
			}
		}
		if len(plain) > 0 {
			if err := updateIniSection("keeper", plain); err != nil {
				return summary, fmt.Errorf("写选路配置失败: %w", err)
			}
		}
	}

	// current 即使不在 accounts 里也要记进历史，否则面板回显有账号、
	// /accounts 却看不到它。schema 0 沿用账号自带 server。
	server := b.Config["server"]
	accounts := append([]BundleAccount(nil), b.Accounts...)
	if b.Current != "" {
		found := false
		for _, a := range accounts {
			if a.User == b.Current {
				found = true
			}
		}
		if !found {
			accounts = append(accounts, BundleAccount{User: b.Current, Server: server})
		}
	}
	src := credentialSource()
	for _, a := range accounts {
		if a.Pass == "" {
			continue // 导出时就没取到密码：只记账号，等用户自己补录
		}
		if err := src.Save(a.User, a.Pass); err != nil {
			return summary, fmt.Errorf("配置已写入，但账号 %s 保存失败: %w", a.User, err)
		}
	}
	for _, a := range accounts {
		srv := a.Server
		if srv == "" {
			srv = server
		}
		if err := RememberAccount(cfgPath, a.User, srv); err != nil {
			return summary, fmt.Errorf("配置已写入，但账号 %s 历史写入失败: %w", a.User, err)
		}
	}
	if b.Current != "" {
		setIniUsername(b.Current)
	}
	return summary, nil
}

// devicePhysicalKeys 从 PC 迁移到手机时必须清空的物理层参数：
// 这些值描述的是来源设备的网卡/DNS/栈配置，在目标设备上无意义甚至有害
// （手机 WiFi 段绑源解析 PC 有线口 DNS 会失败 → 误报门户不可达）。
// 账号、密码、门户地址、词表、免认证时段等均保留，重启后目标设备自行发现物理源。
var devicePhysicalKeys = []string{
	"campus_dns", "v6_peer", "peer_opr", "peer_path",
	"bind_ip", "net_mode", "dual_stack",
}

// StripPhysicalConfig 把 ini 里的物理层参数清空（空值 = 默认/自动发现）。
// 仅供移动端导入后调用；PC 的 CLI import 保留原值（同机同网无需清）。
func StripPhysicalConfig(cfgPath string) error {
	old := cfgPathCached
	cfgPathCached = cfgPath
	defer func() { cfgPathCached = old }()
	blank := map[string]string{}
	for _, k := range devicePhysicalKeys {
		blank[k] = ""
	}
	return updateIniSection("keeper", blank)
}
