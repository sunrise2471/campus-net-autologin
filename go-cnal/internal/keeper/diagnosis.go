package keeper

import "time"

// 五层诊断模型（2026-12-16 双核心决策）：把「连到网但用不了」的成因分为
// 链路、本机、认证、出口、服务五层，每层输出 正常/异常/未知/不适用 + 证据 + 下一步。
// 装配复用守护既有信号，不新增网络探针；服务层由装配层注入探针函数。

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

// ServiceReading 服务层探针读数（公共锚点 + 可选目标）。
type ServiceReading struct {
	OK     bool
	Detail string
}

// Diagnosis 从守护既有信号装配五层诊断。serviceProbe 为服务层探针函数，
// nil = 未接线（服务层输出未知，不编造正常/异常）。
func (d *Daemon) Diagnosis(serviceProbe func() ServiceReading) Diagnosis {
	dg := Diagnosis{At: d.Now()}

	// 链路层：有物理源地址即正常，否则未知。
	src := d.primarySource()
	if src == "" {
		dg.Layers = append(dg.Layers, Layer{ID: LayerLink, Name: "链路", Status: LayerUnknown, Evidence: "未取得物理源地址"})
	} else {
		dg.Layers = append(dg.Layers, Layer{ID: LayerLink, Name: "链路", Status: LayerOK, Evidence: src})
	}

	// 本机层：绑定失效/校园 DNS 异常。
	eg := d.egress()
	switch {
	case !eg.Valid:
		dg.Layers = append(dg.Layers, Layer{ID: LayerLocal, Name: "本机", Status: LayerBad, Evidence: eg.Detail, Action: "重选物理源"})
	case d.DnsBrokenOnUI():
		dg.Layers = append(dg.Layers, Layer{ID: LayerLocal, Name: "本机", Status: LayerBad, Evidence: "校园 DNS 解析异常", Action: "核对 campus_dns"})
	default:
		dg.Layers = append(dg.Layers, Layer{ID: LayerLocal, Name: "本机", Status: LayerOK, Evidence: "绑定与 DNS 正常"})
	}

	// 认证层。
	switch d.State {
	case StateOnline:
		if d.SessionDead || d.acctMismatchOn() {
			dg.Layers = append(dg.Layers, Layer{ID: LayerAuth, Name: "认证", Status: LayerBad, Evidence: d.onlineMismatchEvidence(), Action: "自动重连或切账号"})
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

	// 出口层。
	switch {
	case d.fakeOnline():
		dg.Layers = append(dg.Layers, Layer{ID: LayerEgress, Name: "出口", Status: LayerBad, Evidence: "出口被控", Action: "等待恢复或换链路"})
	case d.L2RestrictedOnUI():
		dg.Layers = append(dg.Layers, Layer{ID: LayerEgress, Name: "出口", Status: LayerBad, Evidence: "出口受限", Action: "等待恢复，勿反复重登"})
	default:
		dg.Layers = append(dg.Layers, Layer{ID: LayerEgress, Name: "出口", Status: LayerOK, Evidence: "公网可达"})
	}

	// 服务层。
	if serviceProbe == nil {
		dg.Layers = append(dg.Layers, Layer{ID: LayerService, Name: "服务", Status: LayerUnknown, Evidence: "未配置服务探针"})
		return dg
	}
	r := serviceProbe()
	if r.OK {
		dg.Layers = append(dg.Layers, Layer{ID: LayerService, Name: "服务", Status: LayerOK, Evidence: r.Detail})
	} else {
		dg.Layers = append(dg.Layers, Layer{ID: LayerService, Name: "服务", Status: LayerBad, Evidence: r.Detail, Action: "目标站点自身问题"})
	}
	return dg
}

// primarySource 取主链路物理源：优先通道读数的第一个 IP，无则空。
func (d *Daemon) primarySource() string {
	views := d.ChannelViews()
	for _, v := range views {
		if v.IP != "" {
			return v.IP
		}
	}
	return ""
}

// acctMismatchOn 账号归属不符的加锁读。
func (d *Daemon) acctMismatchOn() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.acctMismatch
}

// onlineMismatchEvidence 账号不符时的诊断证据，否则空。
func (d *Daemon) onlineMismatchEvidence() string {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.acctMismatch {
		return "在线账号与配置账号不符"
	}
	return ""
}
