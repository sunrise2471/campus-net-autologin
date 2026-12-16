## Task 5: 面板 HTML/CSS 布局

**文件:**
- Modify: `cmd/cnalw/panel.html`
- Modify: `cmd/cnalw/panel.css`
- Test: `cmd/cnalw/panel_tabs_test.go`、`panel_flux_test.go`、`panel_accounts_test.go`

- [ ] **Step 1: 改 HTML：把 `#view-status` 内改为上下分层**

结构：`.home-core`（`section.card.hero` 状态卡 + `section.card#diag-card` 诊断卡）+ `.home-tools`（`section.card#flux-card` + `section.card#account-card`）。保留现有 id（`flux-card`、`diag-card`、`acct-shortcut`、`flux-btn`、`log-btn`、`log-card` 等）以兼容测试与托盘入口。`#diag-card` 内部改为五层行容器 `#layers`。新增 `#account-card`：显示当前配置账号、门户、在线账号与「切账号」按钮（复用 `#acct-shortcut` id 或保留并新增按钮）。

- [ ] **Step 2: 改 CSS：grid 布局**

`#view-status` 用 `display:grid; gap:12px; grid-template-columns:1fr;`；`.home-core` 两卡上下；`.home-tools` 用 `grid-template-columns:1fr 1fr; min-width:0`。保持 `body max-width:480px`、4px 栅格、卡片圆角/间距不变；禁止 `box-shadow/animation/gradient`（测试硬断言）。`#log-card` 跨整行 `grid-column:1/-1`。

- [ ] **Step 3: 跑 Go 结构测试**

```
cd go-cnal && go test ./cmd/cnalw/ -run 'TestPanel'
```
预期：保持全绿；若 `panel_a11y_verify.py` 的「420×760 单屏」断言失败，压缩行高/内边距，或把服务层/明细收进 `details`。

- [ ] **Step 4: 跑浏览器验收**

```
cd go-cnal && python -I scripts/panel_a11y_verify.py
```
预期：0 failed。修复布局溢出（`.card` 宽度 ≤481、触控 ≥44px）。

- [ ] **Step 5: 提交**

```
git commit -m "refactor(panel): 首页重构为双核心+工具卡上下分层"
```

---

## Task 6: 面板 JS 渲染

**文件:**
- Modify: `cmd/cnalw/panel.js`
- Modify: `cmd/cnalw/panel_settings.js`
- Test: `cmd/cnalw/panel_readings_test.go`、新增 `panel_diagnosis_test.go`

- [ ] **Step 1: 新增 `renderDiagnosis(s)`**

从 `s.diagnosis.layers` 渲染五层行：状态点（ok/abnormal/unknown/n/a 对应颜色，取 API 词表，不自造）+ 证据 + 下一步。每层 `#layer-link`、`#layer-local`、`#layer-auth`、`#layer-egress`、`#layer-service`。无数据时显示「未知」。

- [ ] **Step 2: 新增 `renderHomeAccount()`**

`GET /accounts` 取 `current`；显示当前账号、门户、`s.online_user`（在线账号）。账号数 ≤1 时隐藏「切账号」按钮（保留卡片显示当前账号）。不要预填 `#f-account`（会触发 `release_verify.py` 红）。

- [ ] **Step 3: 在 `refresh()` 调用 `renderDiagnosis(s)`；`showView("status")` 调用 `renderHomeAccount()`**

- [ ] **Step 4: 写 Go 结构测试**

```go
func TestPanelDiagnosisRendered(t *testing.T) {
    page := panelPage()
    for _, want := range []string{"renderDiagnosis", "s.diagnosis", "#layers", "层"} {
        if !strings.Contains(page, want) { t.Fatalf("缺 %q", want) }
    }
}
```

- [ ] **Step 5: 跑测试与浏览器验收**

```
cd go-cnal && go test ./cmd/cnalw/ -run 'TestPanel'
cd go-cnal && python -I scripts/release_verify.py
```
预期：全绿。

- [ ] **Step 6: 重导 Android 资产**

```
cd go-cnal && go test ./cmd/cnalw/ -run TestExportPanelPageForBrowser
```
确认 `go-cnal-android/app/src/main/assets/panel.html` 更新。

- [ ] **Step 7: 提交**

```
git commit -m "feat(panel): 五层诊断与首页账号卡渲染"
```

---

## Task 7: DESIGN.md / README / 版本发布

**文件:**
- Modify: `go-cnal/DESIGN.md`
- Modify: `README.md`、`go-cnal/README.md`
- Modify: `go-cnal/docs/release-notes-*.md`、版本号
- Modify: `.claimrail/decisions.json`（如需要）

- [ ] **Step 1: 更新 DESIGN.md**

把信息层级从「状态卡 → 今日流量 → 网络」改为「守护 + 五层诊断（双核心）→ 流量/账号（工具卡）」；补五层诊断卡与账号卡的视觉规则。

- [ ] **Step 2: 更新 README**

首段改为「校园网连接守护与分层诊断」；明确「诊断跨校、自动登录仅 ac_portal 朴素族」；说明能力模型自动隐藏学校特有功能。**不得宣称未验证能力**。

- [ ] **Step 3: 版本号 v2.5.0-go**

`internal/buildinfo/buildinfo.go` 的 `Kernel` 改 `2.5.0-go`，`buildinfo_test` 同步；Android `versionName`/`versionCode` 递增。

- [ ] **Step 4: 写 release notes**

`docs/release-notes-v2.5.0-go.md`：双核心、五层诊断、能力模型、OCR 缺陷修复、首页重构。

- [ ] **Step 5: 构建双端**

```
cd go-cnal && powershell -File scripts/build.ps1
cd go-cnal-android && ./gradlew :app:assembleRelease
```
预期：三 exe + zip；APK 签名成功。

- [ ] **Step 6: 账号迁移验证（电脑）**

安装新版后：`cnal status` / 面板确认 `[accounts]` 三个账号仍在、切换可用、`online_user` 正确。**不提交任何凭据**。

- [ ] **Step 7: 手机端（需 adb 设备）**

用户连接手机后：`adb devices` 出现设备 → `adb install -r <apk>` → 打开首屏确认双核心与工具卡渲染、导入配置包。若设备未连接，记录为「待用户连接后执行」，不得假装完成。

- [ ] **Step 8: 全量测试**

```
cd go-cnal && go test ./... -count=1
```
预期：全绿，贴原样输出。

- [ ] **Step 9: 提交与发布**

```
git commit -m "release: v2.5.0-go 双核心诊断"
git tag v2.5.0-go
```
GitHub Release 按用户确认执行。

---

## 自检

- 规格覆盖：双核心、五层诊断、能力模型、首页布局、诊断验收、OCR 缺陷、双端发布、账号迁移——每项有任务对应。
- 占位符：无 TBD；服务层探针、能力模型、诊断装配均有代码。
- 类型一致性：`LayerID/LayerStatus/Layer/Diagnosis`、`CapabilityID/CapabilityState/Capability/Capabilities` 在任务 1/2/4/5/6 中一致。
