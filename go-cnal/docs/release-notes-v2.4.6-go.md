# v2.4.6-go — L2 探测改用 DoH 独立对照

## 变更

- **L2 出口判断的对照解析从「系统 DNS」改为「DoH 独立解析」**：campus 路 TLS 失败或 campus DNS 解析不到 A 记录时，守护用绑源物理栈请求阿里 DoH（`https://dns.alidns.com/resolve`，钉 `223.5.5.5:443`，加密），拿 A 记录后钉该 IP 再测 TLS。
- 判定表：
  - campus 路活 → `ok`（正常期零额外开销，不触 DoH）；
  - campus 路死 + DoH 路活 → **`dns_broken`（校园 DNS 解析异常）**；
  - campus 路死 + DoH 路也死 → `restricted`（真·出口受限）；
  - DoH 不可得（被出口拦截/证书/绑定失败）→ 回退旧系统解析对照，不引入新误报。
- 面板/托盘状态词区分更准确：校园 DNS 过滤/缺失不再被笼统报成「出口受限」。

## 背景（2026-12-10）

- WiFi 的 DHCP 主 DNS `10.129.17.10` 对 `www.douyin.com`、`github.com` 等公共域名直接不返回 A 记录；系统 DNS（`202.192.159.2`）与 DoH 能返回可用 IP。
- 旧实现用「系统 DNS」做对照，系统 DNS 也可能拿到同一批校园过滤结果，两路一起死 → 误判 `restricted`，把 DNS 问题说成 AC 出口限制。
- DoH 对照绕开校园 DNS，能给出独立证据；DoH 端点本身走物理栈绑源，不受 TUN/系统代理影响。

## 验证

- `go vet ./...` 通过。
- `go test ./... -count=1` 全包通过。
- 新增测试：DoH 判定表（不可得/活/死）、DoH JSON 解析（CNAME 在前、仅 AAAA、Status!=0、空/畸形响应）。
- 真机验证：阿里 DoH 端点证书校验通过（无 `-k`），`https://dns.alidns.com/resolve?name=www.baidu.com&type=A` 返回 `183.2.172.177`。
- 未在真机强制制造「校园 DNS 失败」来触发 DoH 分支；需要在一次实际 DNS 过滤窗口里观察 `dns_broken` 端到端出现。此点如实标注，不宣称已完成端到端复现。

## 已知边界

- DoH 端点默认阿里 `223.5.5.5`；若校园出口拦截该端点，自动回退系统 DNS 对照（旧行为，不新增误报）。
- L2 探针目标仍是 `www.baidu.com`；DoH 对照只回答「这个目标的可达性是否由 DNS 造成」，不对每个网站做 DNS 审计。
- 校园 AC/DPI 的真实出口限制仍无法本地修复；状态会区分「DNS 异常」与「出口受限」。

## 安装

解压 `go-cnal-2.4.6-go-win64.zip`，运行：

```powershell
powershell -ExecutionPolicy Bypass -File scripts\install.ps1
```

用户级安装，不需要管理员权限。