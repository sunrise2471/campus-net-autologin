# 双核心诊断改造实施计划

> **For agentic workers:** 按任务逐个实现，每个任务先写失败测试、跑测试、再实现、再跑测试、提交。测试全绿才可提交。

**Goal:** 把产品重定位为「自动恢复 + 五层诊断」双核心，建立能力模型隐藏学校特有功能，重构首页为上下分层式，修复 OCR 抓到的真实缺陷，并完成双端发布与账号迁移。

**Architecture:** 后端在 `internal/keeper` 新增 `diagnosis.go`（五层结构 + 装配）与 `capability.go`（能力模型），服务层探针在 `service_probe.go`；`/state` 快照新增 `diagnosis` 与 `capabilities` 字段；面板 `panel.html/css/js` 重构为双核心 + 工具卡。OCR 缺陷（flux 陈旧快照、owner 未 trim、本地节流文本、sessNow 泄漏、双 fetch）在功能任务中顺手修复。

**Tech Stack:** Go 1.27、原生 HTML/CSS/JS（WebView2 + Android WebView）、pytest（发布验收）。

---

## 任务总览

| # | 任务 | 验证 |
|---|---|---|
| 0 | OCR 缺陷修复（5 处） | 新测试全绿，`go test ./...` |
| 1 | 能力模型 | capability 测试全绿 |
| 2 | 五层诊断结构与装配 | diagnosis 测试全绿 |
| 3 | 服务层探针 | service 测试全绿 |
| 4 | /state 契约与装配 | 快照测试全绿 |
| 5 | 面板 HTML/CSS 布局 | Go 结构测试 + a11y 脚本 |
| 6 | 面板 JS 渲染 | Go 结构测试 + 浏览器脚本 |
| 7 | DESIGN.md / README / 版本发布 | 文档核对、构建产物、发布说明 |

---

## Task 0: OCR 缺陷修复

### 0.1 flux 陈旧快照（generation token）

**文件:**
- Modify: `internal/keeper/flux_poll.go`
- Test: `internal/keeper/flux_poll_test.go`

- [ ] **Step 1: 写失败测试**

在 `internal/keeper/flux_poll_test.go` 追加：

```go
func TestStoreFluxViewRejectsStaleAfterInvalidate(t *testing.T) {
    d := NewDaemon("")
    d.FetchFlux = func() (map[string]string, error) {
        return map[string]string{"当天流量": "1G"}, nil
    }
    d.InvalidateFlux()      // 切换/作废
    d.StoreFluxView(map[string]string{"当天流量": "1G"}) // 旧账号快照迟到
    // 消费 pending：不得把迟到的旧快照当当前读数
    pending := d.fluxPending.Swap(nil)
    if pending != nil {
        t.Fatalf("作废后的迟到快照被接受，会污染新账号读数")
    }
}
```

- [ ] **Step 2: 跑测试确认失败**

```
cd go-cnal && go test ./internal/keeper/ -run TestStoreFluxViewRejectsStaleAfterInvalidate
```
预期：FAIL（`StoreFluxView` 仍写入 pending）。

- [ ] **Step 3: 实现 generation token**

修改 `internal/keeper/flux_poll.go`：`Daemon` 新增字段 `fluxGen atomic.Uint64`；`InvalidateFlux` 里 `d.fluxGen.Add(1)`。`StoreFluxView` 改为存带 generation 的包装：

```go
type fluxSnapshot struct {
    gen uint64
    data map[string]string
}

func (d *Daemon) InvalidateFlux() {
    d.fluxGen.Add(1)
    d.fluxReset.Store(true)
}

func (d *Daemon) StoreFluxView(data map[string]string) {
    if len(data) == 0 {
        return
    }
    d.fluxPending.Store(&fluxSnapshot{gen: d.fluxGen.Load(), data: data})
}
```

`pollFlux` 里消费 pending 时比较 generation，过期丢弃：

```go
if snap := d.fluxPending.Swap(nil); snap != nil {
    if snap.gen != d.fluxGen.Load() {
        return // 作废后才落盘的旧快照，丢弃
    }
    d.updateFluxView(snap.data, now)
    return
}
```

同时把 `fluxPending.Store(nil)`（reset 分支）保留，但消费处按 generation 校验。`fluxPending` 类型从 `atomic.Pointer[map[string]string]` 改为 `atomic.Pointer[fluxSnapshot]`。

- [ ] **Step 4: 跑测试确认通过**

```
cd go-cnal && go test ./internal/keeper/ -run TestStoreFluxViewRejectsStaleAfterInvalidate
```
预期：PASS。

### 0.2 owner 未 trim

**文件:**
- Modify: `internal/keeper/daemon_probe.go:113-127`
- Test: `internal/keeper/daemon_account_test.go`

- [ ] **Step 1: 写失败测试**

```go
func TestOwnerTrimSpaceMismatch(t *testing.T) {
    d := NewDaemon("")
    d.ConfiguredAccount = func() string { return "user3" }
    d.SessionAlive = func() (SessionState, error) {
        return SessionState{Alive: true, Owner: " user3 "}, nil
    }
    d.observeSession(d.Now(), SessionState{Alive: true, Owner: " user3 "})
    if d.OnlineUser() != "user3" {
        t.Fatalf("owner 未 trim：期望 user3，得 %q", d.OnlineUser())
    }
}
```

- [ ] **Step 2: 跑测试确认失败**

```
cd go-cnal && go test ./internal/keeper/ -run TestOwnerTrimSpaceMismatch
```
预期：FAIL。

- [ ] **Step 3: 实现**

在 `observeSession` 中 `d.onlineUser = st.Owner` 之前：`owner := strings.TrimSpace(st.Owner)`，用 `owner` 赋值并比较。

- [ ] **Step 4: 跑测试确认通过**（同上命令，PASS）

### 0.3 本地节流结构化标记

**文件:**
- Modify: `internal/keeper/health.go`
- Modify: `internal/keeper/daemon_login.go`（设置标记处）
- Test: `internal/keeper/health_test.go`

- [ ] **Step 1: 写失败测试**

```go
func TestLocalThrottleStructured(t *testing.T) {
    d := NewDaemon("")
    d.setState(StateRejected, "登录被拒")
    d.setLocalThrottle(true)
    h := d.Health()
    if h.Reason != "local_throttle" {
        t.Fatalf("期望 local_throttle，得 %q", h.Reason)
    }
    if h.Auth != AuthUnknown {
        t.Fatalf("本地节流应标 unknown，得 %q", h.Auth)
    }
}
```

- [ ] **Step 2: 跑测试确认失败**（`setLocalThrottle` 不存在，编译失败即可算 FAIL）

- [ ] **Step 3: 实现**

`health.go` 的 `StateRejected` 分支去掉 `Contains(detail, "本地节流")` 文本反推，改读结构化标记：

```go
case StateRejected:
    h.Auth = AuthOffline
    h.Action = ActionCooldown
    h.Reason = "portal_rejected"
    if d.localThrottle.Load() {
        h.Auth = AuthUnknown
        h.Reason = "local_throttle"
    } else if d.AccountFrozen() {
        h.Reason = "account_frozen"
    }
```

在 `daemon_login.go` 触发本地节流处 `d.localThrottle.Store(true)`，非节流路径 `d.localThrottle.Store(false)`。`Daemon` 新增 `localThrottle atomic.Bool`（与 `autoReconnect` 同风格）。

- [ ] **Step 4: 跑测试确认通过**

### 0.4 sessNow 在 flux 熔断窗口被延迟消费

**文件:**
- Modify: `internal/keeper/daemon_probe.go:32-37`
- Test: `internal/keeper/daemon_probe_test.go`

- [ ] **Step 1: 写失败测试**

```go
func TestSessNowConsumedDuringFluxCircuit(t *testing.T) {
    d := NewDaemon("")
    d.SessionAlive = nil
    d.FetchFlux = func() (map[string]string, error) { return map[string]string{}, nil }
    d.fluxOffUntil = d.Now().Add(time.Hour) // 熔断窗口内
    d.RequestSessionCheck()
    d.probeSession() // 应消费请求，不泄漏
    if d.sessNow.Load() {
        t.Fatalf("sessNow 在熔断窗口内未被消费")
    }
}
```

- [ ] **Step 2: 跑测试确认失败**

- [ ] **Step 3: 实现**

`probeSession` 最前面先消费 `sessNow`（在熔断判断之前）：

```go
force := d.sessNow.Swap(false)
if d.SessionAlive == nil && now.Before(d.fluxOffUntil) {
    return
}
if !force && !d.sessAt.IsZero() && now.Sub(d.sessAt) < sessionProbeInterval {
    return
}
```

- [ ] **Step 4: 跑测试确认通过**

### 0.5 单 tick 双 fetch 防重

**文件:**
- Modify: `internal/keeper/flux_poll.go`（pollFlux 开头）
- Test: `internal/keeper/flux_poll_test.go`

- [ ] **Step 1: 写失败测试**

```go
func TestPollFluxNoDuplicateFetchInTick(t *testing.T) {
    d := NewDaemon("")
    calls := 0
    d.FetchFlux = func() (map[string]string, error) {
        calls++
        return map[string]string{"当天流量": "1G"}, nil
    }
    d.InvalidateFlux()
    d.Tick() // probeSession 与 pollFlux 同拍，只应 fetch 一次
    if calls > 1 {
        t.Fatalf("单 tick 多次 fetch：%d", calls)
    }
}
```

- [ ] **Step 2: 跑测试确认失败**（reset 分支清空 `fluxQueriedAt`，导致第二次 fetch）

- [ ] **Step 3: 实现**

`pollFlux` 的 reset 分支只清视图与节流，不清本拍已消费标记：把 `d.fluxQueriedAt = time.Time{}` 移除，保留 `fluxAt` 清零仅在无本拍读数时。具体：reset 分支不写 `fluxQueriedAt`；在 `pollFlux` 开头 `if d.fluxQueriedAt.Equal(now) { return }` 之前不重复清空。确保 `probeSessionOnce` 查过的同拍标记不被 reset 覆盖。

- [ ] **Step 4: 跑测试确认通过**

- [ ] **Step 5: 提交**

```
git add -A && git commit -m "fix(keeper): 修复 OCR 审查的 flux/owner/节流/探针缺陷"
```

---

## Task 1: 能力模型

**文件:**
- Create: `internal/keeper/capability.go`
- Modify: `internal/app/compose_api.go`（装配 capabilities）
- Test: `internal/keeper/capability_test.go`

- [ ] **Step 1: 写失败测试**

```go
func TestCapabilitiesAssembly(t *testing.T) {
    cfg := daemonConfig{FluxPath: "/x", DualStack: true, V6Peer: "1::2", MultiChannel: false, FreeWindows: ""}
    caps := CapabilitiesFor(cfg)
    if caps.Get(CapFlux).State != CapSupported {
        t.Fatalf("flux_path 非空应支持")
    }
    if caps.Get(CapDualStack).State != CapSupported {
        t.Fatalf("dual_stack+v6_peer 应支持")
    }
    if caps.Get(CapMultiChannel).State != CapUnsupported {
        t.Fatalf("未启用多通道应不支持")
    }
    if caps.Get(CapFreeWindow).State != CapUnsupported {
        t.Fatalf("无免认证配置应不支持")
    }
}
```

- [ ] **Step 2: 跑测试确认失败**（`CapabilitiesFor` 不存在）

- [ ] **Step 3: 实现 `internal/keeper/capability.go`**

```go
package keeper

import "cnal/internal/app" // 仅用于类型，若耦合过紧改为在 app 层装配

// 以下类型放 keeper，装配放 app（避免 keeper 依赖 app 配置类型，测试用字段注入）
```

实际更简洁：能力模型类型放 keeper，装配函数放 app（`compose_api.go`），测试用 app 的 `daemonConfig`。在 `capability.go` 定义：

```go
package keeper

type CapabilityID string

const (
    CapFlux        CapabilityID = "flux"
    CapFreeWindow  CapabilityID = "free_window"
    CapDualStack   CapabilityID = "dual_stack"
    CapMultiChannel CapabilityID = "multi_channel"
    CapAccountSwitch CapabilityID = "account_switch"
)

type CapabilityState string

const (
    CapSupported   CapabilityState = "supported"
    CapUnsupported CapabilityState = "unsupported"
    CapUnknown     CapabilityState = "unknown"
)

type Capability struct {
    ID    CapabilityID  `json:"id"`
    State CapabilityState `json:"state"`
}

type Capabilities struct {
    List []Capability `json:"list"`
}

func (c Capabilities) Get(id CapabilityID) Capability {
    for _, x := range c.List {
        if x.ID == id {
            return x
        }
    }
    return Capability{ID: id, State: CapUnknown}
}
```

在 `internal/app/compose_api.go` 增加装配（读取 `cfg` 各字段）：

```go
func CapabilitiesFor(cfg daemonConfig) keeper.Capabilities {
    var list []keeper.Capability
    add := func(id keeper.CapabilityID, on bool) {
        state := keeper.CapUnsupported
        if on { state = keeper.CapSupported }
        list = append(list, keeper.Capability{ID: id, State: state})
    }
    add(keeper.CapFlux, cfg.FluxPath != "")
    add(keeper.CapFreeWindow, cfg.FreeWindows != "")
    add(keeper.CapDualStack, cfg.DualStack && cfg.V6Peer != "")
    add(keeper.CapMultiChannel, cfg.MultiChannel)
    add(keeper.CapAccountSwitch, true) // 登录限族内始终提供
    return keeper.Capabilities{List: list}
}
```

- [ ] **Step 4: 跑测试确认通过**

- [ ] **Step 5: 提交**

```
git commit -m "feat(keeper): 能力模型——学校特有功能声明支持状态"
```

---

## Task 2: 五层诊断结构与装配

**文件:**
- Create: `internal/keeper/diagnosis.go`
- Modify: `internal/keeper/daemon_view.go`（增加 `Diagnosis()` 读取）
- Test: `internal/keeper/diagnosis_test.go`

- [ ] **Step 1: 写失败测试**

```go
func TestDiagnosisLayers(t *testing.T) {
    d := NewDaemon("")
    d.State = StateOnline
    d.setSessionDead(false)
    d.V6State = "online"
    d.l1RedSessionAlive = false
    dg := d.Diagnosis()
    if len(dg.Layers) != 5 {
        t.Fatalf("期望 5 层，得 %d", len(dg.Layers))
    }
    for _, id := range []keeper.LayerID{LayerLink, LayerLocal, LayerAuth, LayerEgress, LayerService} {
        _, ok := dg.Layer(id)
        if !ok { t.Fatalf("缺层 %s", id) }
    }
}
```

- [ ] **Step 2: 跑测试确认失败**

- [ ] **Step 3: 实现 `internal/keeper/diagnosis.go`**

```go
package keeper

import "time"

type LayerID string

const (
    LayerLink    LayerID = "link"
    LayerLocal   LayerID = "local"
    LayerAuth    LayerID = "auth"
    LayerEgress  LayerID = "egress"
    LayerService LayerID = "service"
)

type LayerStatus string

const (
    LayerOK      LayerStatus = "ok"
    LayerBad     LayerStatus = "abnormal"
    LayerUnknown LayerStatus = "unknown"
    LayerNA      LayerStatus = "n/a"
)

type Layer struct {
    ID       LayerID    `json:"id"`
    Name     string     `json:"name"`
    Status   LayerStatus `json:"status"`
    Evidence string     `json:"evidence,omitempty"`
    Action   string     `json:"action,omitempty"`
}

type Diagnosis struct {
    Layers []Layer `json:"layers"`
    At     time.Time `json:"at"`
}

func (dg Diagnosis) Layer(id LayerID) (Layer, bool) {
    for _, l := range dg.Layers {
        if l.ID == id {
            return l, true
        }
    }
    return Layer{}, false
}

// Diagnosis 从守护现有信号装配五层诊断；不新增网络探针（服务层除外，见 Task 3）。
func (d *Daemon) Diagnosis() Diagnosis {
    dg := Diagnosis{At: d.Now()}
    // 链路层：有源地址即正常，否则未知
    src := d.v4SourceForUI()
    if src == "" {
        dg.Layers = append(dg.Layers, Layer{ID: LayerLink, Name: "链路", Status: LayerUnknown, Evidence: "未取得物理源地址"})
    } else {
        dg.Layers = append(dg.Layers, Layer{ID: LayerLink, Name: "链路", Status: LayerOK, Evidence: src})
    }
    // 本机层：绑定降级/DNS 异常
    eg := d.egress()
    if !eg.Valid {
        dg.Layers = append(dg.Layers, Layer{ID: LayerLocal, Name: "本机", Status: LayerBad, Evidence: eg.Detail, Action: "重选物理源"})
    } else if d.DnsBrokenOnUI() {
        dg.Layers = append(dg.Layers, Layer{ID: LayerLocal, Name: "本机", Status: LayerBad, Evidence: "校园 DNS 解析异常", Action: "核对 campus_dns"})
    } else {
        dg.Layers = append(dg.Layers, Layer{ID: LayerLocal, Name: "本机", Status: LayerOK, Evidence: "绑定与 DNS 正常"})
    }
    // 认证层
    switch d.State {
    case StateOnline:
        if d.SessionDead || d.acctMismatchOn() {
            dg.Layers = append(dg.Layers, Layer{ID: LayerAuth, Name: "认证", Status: LayerBad, Evidence: d.onlineMismatchEvidence(), Action: "自动重连/切账号"})
        } else {
            dg.Layers = append(dg.Layers, Layer{ID: LayerAuth, Name: "认证", Status: LayerOK, Evidence: d.OnlineUser()})
        }
    case StateOffline:
        dg.Layers = append(dg.Layers, Layer{ID: LayerAuth, Name: "认证", Status: LayerBad, Evidence: d.Detail, Action: "自动重连"})
    case StatePortalDown:
        dg.Layers = append(dg.Layers, Layer{ID: LayerAuth, Name: "认证", Status: LayerUnknown, Evidence: "门户不可达"})
    default:
        dg.Layers = append(dg.Layers, Layer{ID: LayerAuth, Name: "认证", Status: LayerUnknown})
    }
    // 出口层
    if d.fakeOnline() {
        dg.Layers = append(dg.Layers, Layer{ID: LayerEgress, Name: "出口", Status: LayerBad, Evidence: "出口被控", Action: "等待恢复或换链路"})
    } else if d.L2RestrictedOnUI() {
        dg.Layers = append(dg.Layers, Layer{ID: LayerEgress, Name: "出口", Status: LayerBad, Evidence: "出口受限", Action: "等待恢复，勿反复重登"})
    } else {
        dg.Layers = append(dg.Layers, Layer{ID: LayerEgress, Name: "出口", Status: LayerOK, Evidence: "公网可达"})
    }
    // 服务层：由 ServiceProbe 缝提供，未接线为未知
    if d.ServiceProbe != nil {
        r := d.ServiceProbe()
        if r.OK {
            dg.Layers = append(dg.Layers, Layer{ID: LayerService, Name: "服务", Status: LayerOK, Evidence: r.Detail})
        } else {
            dg.Layers = append(dg.Layers, Layer{ID: LayerService, Name: "服务", Status: LayerBad, Evidence: r.Detail, Action: "目标站点自身问题"})
        }
    } else {
        dg.Layers = append(dg.Layers, Layer{ID: LayerService, Name: "服务", Status: LayerUnknown, Evidence: "未配置服务探针"})
    }
    return dg
}
```

`Daemon` 需新增：`v4SourceForUI() string`、`onlineMismatchEvidence() string`、`ServiceProbe func() ServiceReading`。`acctMismatchOn` 若不存在，用 `d.acctMismatch`（加锁读）。

- [ ] **Step 4: 跑测试确认通过**

- [ ] **Step 5: 提交**

```
git commit -m "feat(keeper): 五层诊断模型结构与装配"
```

---

## Task 3: 服务层探针

**文件:**
- Create: `internal/keeper/service_probe.go`
- Modify: `internal/app/compose_daemon.go`（注入 ServiceProbe）
- Modify: `internal/app/config.go`（新增 `ServiceTargets []string`，配置键 `service_targets`）
- Test: `internal/keeper/service_probe_test.go`

- [ ] **Step 1: 写失败测试**

```go
func TestServiceProbeTargets(t *testing.T) {
    targets := []string{"www.baidu.com"}
    p := NewServiceProbe(targets)
    r := p.Probe()
    _ = r // 网络在 CI 可能不通，只断言不 panic 且结构完整
    if r == nil {
        t.Fatalf("Probe 不应返回 nil")
    }
}
```

- [ ] **Step 2: 跑测试确认失败**（`NewServiceProbe` 不存在）

- [ ] **Step 3: 实现 `internal/keeper/service_probe.go`**

```go
package keeper

import "net/http"

type ServiceReading struct {
    OK     bool
    Detail string
}

type ServiceProbe struct {
    targets []string
    client  *http.Client
}

func NewServiceProbe(targets []string) *ServiceProbe {
    return &ServiceProbe{targets: targets, client: &http.Client{Timeout: 5 * 1000_000_000}} // 5s
}

func (p *ServiceProbe) Probe() ServiceReading {
    if len(p.targets) == 0 {
        return ServiceReading{OK: false, Detail: "未配置服务探针目标"}
    }
    for _, t := range p.targets {
        resp, err := p.client.Get("https://" + t + "/")
        if err != nil {
            continue
        }
        resp.Body.Close()
        if resp.StatusCode < 500 {
            return ServiceReading{OK: true, Detail: "目标可达：" + t}
        }
    }
    return ServiceReading{OK: false, Detail: "目标站点不可达或异常"}
}
```

在 `config.go` 加 `ServiceTargets []string`，解析 `service_targets`（逗号分隔）。`compose_daemon.go` 注入 `d.ServiceProbe = keeper.NewServiceProbe(cfg.ServiceTargets).Probe`。

- [ ] **Step 4: 跑测试确认通过**

- [ ] **Step 5: 提交**

```
git commit -m "feat(keeper): 服务层探针（公共锚点+可选目标）"
```

---

## Task 4: /state 契约与装配

**文件:**
- Modify: `internal/api/api.go`（Snapshot 加字段）
- Modify: `internal/app/compose_api.go`（填充 diagnosis、capabilities）
- Test: `internal/app/compose_api_test.go`（或 `api` 快照测试）

- [ ] **Step 1: 写失败测试**

```go
func TestSnapshotHasDiagnosisAndCaps(t *testing.T) {
    // 组装后 Snapshot 非空，含 diagnosis.layers 与 capabilities.list
    // 用现有组装函数构造，断言字段存在
}
```

- [ ] **Step 2: 跑测试确认失败**

- [ ] **Step 3: 实现**

`Snapshot` 增加：

```go
Diagnosis    keeper.Diagnosis  `json:"diagnosis,omitempty"`
Capabilities keeper.Capabilities `json:"capabilities,omitempty"`
```

`compose_api.go` 装配处填充 `Diagnosis: d.Diagnosis()`、`Capabilities: CapabilitiesFor(cfg)`。

- [ ] **Step 4: 跑测试确认通过**

- [ ] **Step 5: 提交**

```
git commit -m "feat(api): 状态快照暴露五层诊断与能力"
```

---

