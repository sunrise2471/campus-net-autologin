# v2.4.9-go / Android 0.1.6 — 通用性与稳定性（配置面 + 配置包 + 自启）

> 2026-12-14。主题：把「异校可用、换机可搬、重启自恢复」三件事补齐。
> 四个工作包全部落地，判据见文末验收记录。

## Windows（v2.4.9-go）

1. **通用配置面**：面板高级设置新增 6 个异校键——`login_path`、`flux_path`、
   `probe_host`、`probe_path`、`net_mode`（auto/bound/system 下拉）、
   `login_page_marks`。异校用户不再手改 ini；保存走统一校验闸（半写不得发生）。
2. **配置包导出/导入**：`cnal export` 生成 `cnal-config.json`（schema v1，
   含明文密码——文件权限 0600，导入后立即删除）；`cnal import --from <path>`
   全量校验后写入（未知键忽略并计数，旧 accounts-only 格式兼容）；`--dry-run`
   只校验不落盘。账号、词表、双栈参数、免认证时段一次搬齐。
3. **托盘看护**：安装时注册计划任务 `CampusNetAutoLogin-Go-Watchdog`（每 5 分钟，
   `cnalw --quiet`），托盘崩溃/误杀后 5 分钟内自起；单实例锁防双开。
4. **内核版本可见**：面板状态页显示「内核 2.4.9-go」；版本唯一出处
   `internal/buildinfo`（`buildinfo_test` 断言与 build.ps1 一致，漂移即红）。
5. **异校指纹**：`cnal detect --fingerprint` 输出脱敏指纹（Server 头/登录页标题/
   Location query 中 IP、MAC、wlanuserip 等全部打码）+ 三行配置草稿（绝不含凭据）。

## Android（0.1.6 / versionCode 7）

1. **开机自启**：`BOOT_COMPLETED` → 查凭据健康度 → usable>0 才起前台服务；
   没保存账号静默跳过，不骚扰新机用户。
2. **首配不再写死端点**：`login_path` 从 AAR 导出的 `Mobile.defaultLoginPath()`
   读取（唯一出处 protocol 包），Go 侧改默认时手机不再写回旧值。
3. **配置包导入**：首屏新增「导入配置包」按钮（SAF 文件选择器，不引
   androidx.activity），选 `cnal-config.json` 一次搬齐配置+账号+密码，凭据经
   CredentialSink 落 Keystore。
4. **内核版本可见**：首屏状态行显示「（内核 2.4.9-go）」。
5. `build-release.ps1` 增加 AAR 强制重编（`-SkipAar` 才跳过）：gomobile bind
   失败即中止，杜绝手机跑旧内核；构建前打印内核版本。

## 清理

- 删除零引用 legacy：`cnal_bridge.py`、`cnald_bridge.py`（Python 换役遗留，
  grep 确认全仓无引用）。

## 验收记录（2026-12-14）

- `go test ./... -count=1`：15 包全绿（含新增 buildinfo/bundle/fingerprint 测试）。
- `panel_a11y_verify.py`：21 passed / 0 failed（含 6 个新控件与 net_mode 三档断言）。
- `panel_channels_verify.py`：5 passed / 0 failed。
- `go vet ./...`：0 issues。
- AAR 重编（arm64，GOPROXY=goproxy.cn）：`javap` 确认导出 `kernelVersion`/
  `importBundle`/`defaultLoginPath`。
- Android `testDebugUnitTest` 全绿（新增 BootReceiverTest）；
  `assembleRelease` 签名成功（CNAL 证书 SHA-256 `9f2f767f…`）。
- 真机轮次（A 系判据）：开机自启、配置包 PC→手机导入实测随下次真机验收补录。

## 升级说明

- Windows：解压 zip 覆盖安装，或 `scripts/update.ps1 -Restart`。
- Android：`scripts/build-release.ps1` 出包后覆盖安装；凭据/配置跨更新保留
  （0.1.4→0.1.5 已实测）。
