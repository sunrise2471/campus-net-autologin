package app

import (
	"fmt"
	"time"

	"cnal/internal/keeper"
	"cnal/internal/protocol"
)

// newDaemon 装配守护状态机与它的全部探针/动作缝（L1 锚点、门户可达、
// v6 四态、L2 出口、查流量、登录）。纯接线：阈值与语义都在 keeper 里。
func newDaemon(cfg daemonConfig, p *plumbing) *keeper.Daemon {
	d := keeper.NewDaemon(cfg.FreeWindows)
	d.SetAutoReconnect(cfg.AutoReconnect)                 // ini 初始开关（面板/托盘可热改）
	d.SetAutoAccountCorrect(cfg.AutoAccountCorrect)       // ini 初始开关（默认关：守护不主动动网络）
	d.SetResponseMarks(cfg.Response)                      // [response] 词表（启动前）
	d.SetBackoff(cfg.RejectBackoff, cfg.TransientBackoff) // 退避可配（启动前）
	// 当前配置账号：内存指向源（面板热切换同步更新），内核不读 ini。
	// 账号归属判定（2026-12-09）：在线账号非空且 != 它 → account_mismatch。
	d.ConfiguredAccount = iniUsername
	// 门户拒绝原文 → 内核账号级冻结闸门（2026-12-10 事故）：切号路径报的
	// 冻结原先不通知内核，冻结期内守护仍按 15 分钟周期重试切号，冻结越撞
	// 越深；冻结是账号级的，同账号的其它设备跟着一起断网。
	p.noteRejection = d.NoteAccountRejection
	// 物理 v4 源变化（重发现/注入重绑）→ 下一拍立即重核会话归属，不等 60s
	// 节流——旧源的门户读数不能冒充新源的会话真值。
	p.onSourceChanged = d.RequestSessionCheck
	// 定期跟随内核路由偏好源（2026-12-10 事故）：守护不能一直捆在旧卡上——
	// 新插网线/切网后 Windows 默认路由已换，用户流量走了另一条链路，守护却
	// 还在盯旧卡（状态全绿但用户上不了网）。rd 只在自动发现路径存在；bind_ip
	// 与安卓注入源是用户/平台显式选择，不抢方向盘。回调须立即返回，探测放异步。
	d.OnSourceAudit = func() {
		if p.rd != nil {
			go p.rd.force(time.Now())
		}
	}
	// 用户路径首次转红（多网卡错位）立即审计：与定期审计同一动作，只是不等 60s。
	d.OnUserPathBroken = func() {
		if p.rd != nil {
			go p.rd.force(time.Now())
		}
	}
	// 流量能力（只读）：零值配置回落内核默认 10 分钟 / 80,90。
	d.SetFluxPollInterval(cfg.FluxPollInterval)
	if cfg.FluxWarnAt > 0 {
		d.SetFluxWarnThresholds(cfg.FluxWarnAt, cfg.FluxCriticalAt)
	}
	d.ProbeOnline = func() bool {
		out := probeAnchor(p.probe, cfg)
		p.setL1(out)
		return out.OK
	}
	// 用户路径读数（系统栈，与浏览器同路）：只展示，不参与判定。
	d.UserPath = func() keeper.PathReading {
		if p.systemProbe == nil {
			return keeper.PathReading{}
		}
		out := probeAnchor(p.systemProbe, cfg)
		return keeper.PathReading{OK: out.OK, Known: true, Detail: out.Detail}
	}
	d.PortalAlive = func() bool {
		// 门户可达是「需要域名解析」的操作：绑源解析成功走绑源钉 IP，
		// auto 下失败转系统栈（TUN 接管时与浏览器同路）；bound 手动模式
		// 解析失败则返回 false（fail-closed，不猜地址）。
		r := p.routePortalProbe()
		if r.client == nil {
			return false
		}
		_, err := r.client.Get(cfg.Server+cfg.LoginPage, nil, r.pin)
		return err == nil
	}
	// 出口健康门槛（2026-11-18 三连登录实证）：本地绑定失效/绑源到不了
	// 门户时，内核不发凭据，先报状态让组合根重选。
	d.EgressHealth = p.egressHealth
	// 物理源重发现只在 bind_ip 未钉源时装配（rd 为 nil 即手工钉源/安卓注入）。
	if p.rd != nil {
		d.OnPortalDown = func() { p.rd.tick(time.Now()) }
		// 绑定失效：先把当前源标降级（避免下一轮又选回刚死的候选），再立即
		// 重选（rd.force 自带 5s 下限）。死源多留一秒都在放大「探测/动作
		// 两套网络观」的窗口。
		d.OnEgressInvalid = func() {
			now := time.Now()
			if p.picker != nil {
				p.picker.Down(p.currentV4(), now)
			}
			p.rd.force(now)
		}
	} else if _, _, injected := physicalSources(); injected {
		// 安卓注入模式无 rd：两个出口失效信号都不能丢——通知 SourceStale
		// 让 Kotlin 重新注入物理源（2026-11-24 源失效自愈，D-09）。
		//   - OnEgressInvalid：网卡 IP 被摘、绑不上；
		//   - OnPortalDown：绑源有效却到不了门户（连到无校园路由的 Wi-Fi）。
		// 两者汇到同一个带防抖的入口，一次失效只重注入一次。
		// 钉源模式（用户显式意图）不接——保持「不抢方向盘」语义。
		d.OnEgressInvalid = func() { p.notifySourceStale() }
		d.OnPortalDown = func() { p.notifySourceStale() }
	}
	// v6 四态观察（规格 §5.1）：S0 本机无 v6 / S1 不可观测（无入口或握手无响应）
	// / S2a 在线 / S2b 未在线。绝不把 S1 塌缩成"不可达"（#8 误报）。
	d.ProbeV6 = func() string {
		if p.currentV6() == nil {
			return "no_address"
		}
		resp, err := p.handshakeOnce()
		if err != nil {
			return "unobservable"
		}
		return string(protocol.InterpretHandshake(resp))
	}
	// L2 出口策略观察：实现与 DoH 对照在 l2_probe.go（2026-12-10 起
	// 优先用 DoH 独立解析区分「校园 DNS 不可用」与「真·出口受限」）。
	d.ProbeL2 = func() string { return p.probeL2(cfg) }
	d.FetchFlux = func() (map[string]string, error) { return p.fluxQuery(cfg) }
	// 多通道观察（2026-11-20 双通道 M1）：只观察、零凭据——每张物理卡各自
	// 一份认证态（门户按源 IP 记会话）。当前绑定源不在其列（主链路已在判）。
	wireChannels(d, p, cfg)
	// 通道级自愈（M2）：默认关（11-19 纪律）；开启后未认证通道各自登录，
	// 凭据绑**该通道的源 IP** 发往用户配置的门户，速率闸门与主链路共用
	// 同一份账号级额度（p.rl 是单例）。
	d.SetMultiChannel(cfg.MultiChannel)
	d.ChannelLogin = func(v keeper.ChannelView) (string, error) {
		resp, err := p.channelLogin(cfg, ChannelRef{ID: v.ID, Iface: v.Iface, IP: v.IP})
		// 通道登录事件可见（2026-11-21 复盘：通道自愈/失败在状态日志里无痕，
		// 一条「通道」行都搜不到，排查只能靠 /state 反推）。每次尝试一行，
		// 频率与主登录同受闸门约束，量级安全。
		if path := LogFilePath(); path != "" {
			event := fmt.Sprintf("通道登录(%s %s)完成", v.Iface, v.IP)
			if err != nil {
				event = fmt.Sprintf("通道登录(%s %s)失败: %v", v.Iface, v.IP, err)
			}
			_ = AppendEvent(path, EventClock(), event)
		}
		return resp, err
	}
	// 会话级存活探针（2026-11-11 实证：userflux 是账号级读数，会话释放后仍有
	// 数据 → 只靠 flux 判不出「会话没了」，守护不会自动重登）。
	// 走与登录同一个门户入口的 online_check（按请求源地址认栈、构造上无凭据），
	// 选路只走绑源（服务出口同路）；绑源不可达返回未知，不转系统栈。
	d.SessionAlive = func() (keeper.SessionState, error) {
		// 只走绑源：自动认证/判死的会话真值必须与服务出口同路。回退系统栈
		// 会造成「A 出口报状态、B 出口问会话」，正是 2026-11-18 17:48 的形态。
		st, err := p.onlineV4Bound(cfg)
		if err != nil {
			return keeper.SessionState{}, err // 未知：不推进判死（门户不可达属离线分支职权）
		}
		// 2026-12-09：门户报的在线账号随真值进内核——只回 bool 会让守护
		// 看不到「在线的是 user1，配置的是 user3」，静默挂错账号。
		return keeper.SessionState{Alive: st.Online, Owner: st.Username}, nil
	}
	// 登录缝：速率闸门先行（闸门不开不触网），成功记账。
	d.Login = func() (string, error) {
		// 二次防线：内核门槛放行后出口仍可能在这几微秒内失效——绝不把凭据
		// 交给一条正在报「不可用」的出口（2026-11-18 不变量）。
		if eg := p.egressHealth(); !eg.Valid {
			detail := eg.Detail
			if detail == "" {
				detail = "出口不可用"
			}
			if eg.Reason == keeper.EgressPortalUnreachable {
				return "", fmt.Errorf("%w：%s", keeper.ErrEgressPortalUnreachable, detail)
			}
			return "", fmt.Errorf("%w：%s", keeper.ErrEgressInvalid, detail)
		}
		if !p.rl.AllowAutoLogin() {
			return "", fmt.Errorf("%w：滚动 1 小时自动登录已达上限，闸门关闭 15 分钟", keeper.ErrRateCapped)
		}
		// 自动登录尝试落状态日志（2026-11-13 排查教训：登录风暴在日志里无痕，
		// 只能靠速率闸门状态反推）。每次尝试一行，30s 闸限流，量级安全。
		if path := LogFilePath(); path != "" {
			_ = AppendEvent(path, EventClock(), "自动登录尝试（速率闸门放行）")
		}
		resp, err := p.action.Do()
		if err != nil {
			return "", err
		}
		p.rl.RecordSuccess(time.Now())
		return resp.Resp, nil
	}
	return d
}

