package keeper

import "net/http"
import "time"

// 服务层探针：判断目标站点自身是否正常，区分「校园网故障」与「目标站点故障」。
// 目标为公共锚点 + 用户可选常访问站点；未配置时不编造正常/异常。

type ServiceProbe struct {
	targets []string
	client  *http.Client
}

// NewServiceProbe 构造服务层探针。targets 为逗号分隔的域名，空 = 未配置。
func NewServiceProbe(targets []string) *ServiceProbe {
	return &ServiceProbe{
		targets: targets,
		client:  &http.Client{Timeout: 5 * time.Second},
	}
}

// Probe 逐个目标探测；任一可达即视为服务层正常，全部不可达判异常。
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
