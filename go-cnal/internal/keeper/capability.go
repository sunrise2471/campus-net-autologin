package keeper

// 能力模型：对学校特有功能声明「支持 / 不支持 / 未知」。
// 不支持时 UI 自动隐藏、内核停止相关请求，不把参考校事实当普遍假设。

type CapabilityID string

const (
	CapFlux          CapabilityID = "flux"
	CapFreeWindow    CapabilityID = "free_window"
	CapDualStack     CapabilityID = "dual_stack"
	CapMultiChannel  CapabilityID = "multi_channel"
	CapAccountSwitch CapabilityID = "account_switch"
)

type CapabilityState string

const (
	CapSupported   CapabilityState = "supported"
	CapUnsupported CapabilityState = "unsupported"
	CapUnknown     CapabilityState = "unknown"
)

type Capability struct {
	ID    CapabilityID   `json:"id"`
	State CapabilityState `json:"state"`
}

type Capabilities struct {
	List []Capability `json:"list"`
}

// Get 取指定能力；未声明时返回 unknown，UI 按「未知」处理而非「支持」。
func (c Capabilities) Get(id CapabilityID) Capability {
	for _, x := range c.List {
		if x.ID == id {
			return x
		}
	}
	return Capability{ID: id, State: CapUnknown}
}
