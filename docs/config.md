# 配置说明（config.ini）

配置文件在 `%LOCALAPPDATA%\campus-net-autologin\`（与 keeper.log、keeper.lock 同目录）。
改完需重启生效（配置只在启动时读取）；也可在面板设置里改账号密码服务器并即时生效。

```ini
[keeper]
server =                            # 认证服务器（留空：向导自动探测或手填，不预填任何学校）
username = 你的账号                   # 首次运行引导填入；密码存系统凭据管理器
password = <keyring>                 # 占位——真实密码在 Windows 凭据管理器
probe_ips = 223.5.5.5,119.29.29.29   # L1 公网探测锚点（IP 直连，绕 DNS）
campus_dns =                         # 校园网 DNS IP（留空：Windows 从物理网卡自动获取）
dual_stack = false                   # true = 登录自动握手对端并携带 ipv4or6（E4 一次认证绑两栈；v6 掉线自动回真）
v6_peer =                            # 对端栈入口裸 v6 字面量（如 1::2）；空 = 双栈关闭
peer_opr =                           # 对端握手操作名（校事实词表，异校必配；汕大实测 ipv4or6online）
peer_path = /ac_portal/login.php     # 对端端点路径（校事实，来自门户 JS 字面量）
probe_timeout = 3                    # 探测超时秒数（1~15）
login_timeout = 0                    # 登录超时秒数；0=自适应 max(6, 2×probe_timeout)，慢门户可调大
interval = 3                         # 探测周期秒数（钳制 1~300）
auto_reconnect = true                # false=只探测报状态、掉线不自动登录（面板"掉线自动重连"开关；"立即检测重连"按钮仍可单次手动触发）
multi_channel = false               # true=未认证的其它网卡自动补登（面板「多通道自愈」开关；与主链路共用账号级登录预算，主链路掉线时先修主）
free_windows =                       # 免认证时段（如 23:30-06:30，逗号分隔多段）：该时段网络无需登录，守护不判死不自动重登，面板显示"免认证时段"
reject_backoff = 600                 # 硬错误（密码/额度）退避秒数（60~86400）
transient_backoff = 30               # 瞬态错误（时段切换竞态）短退避（5~600）
portal_down_wait = 30                # 认证服务器不可达时等待秒数（5~600）
ssl_verify = false                   # 自签证书门户保持 false
bind_ip =                            # 高级：手动指定物理网卡 IP（默认自动发现）
strict_interface_bind = true         # Windows 默认严格；false=接口绑定失败时降级为仅绑源 IP
net_mode = auto                      # auto/bound/system；system 是显式专家覆盖，会绕过物理栈
service_targets =                    # 服务层诊断目标（逗号分隔域名，如 www.baidu.com,example.com）；空=服务层显示未知
clash_api_url =                      # 可选：mihomo 外部控制器（仅本机 loopback）
clash_api_secret =                   # 控制器密钥（没设留空）
login_page = /ac_portal/default/pc.html?tabs=pwd
login_path = /ac_portal/login.php     # 登录 POST 端点（异校不同路径时改这里）
flux_path = /ac_portal/userflux       # 查流量端点（异校不同路径时改这里）
probe_path = /generate_204            # 在线探测路径（锚点不提供此路径时改这里）
probe_host = connect.rom.miui.com     # 204 探测的 Host 头（自定义锚点且校验 Host 时改）
user_agent = Mozilla/5.0 ...         # 部分门户校验 UA

[accounts]
# 多账号历史（面板自动维护，也可手改）。序号=最近使用顺序（1 最新），
# 值=账号|服务器；切换在面板「历史账号」下拉选中即切，当前账号以
# [keeper] username 为准。
# 密码**不进 ini**——按用户名存 Windows 凭据管理器（同主凭据机制），
# keyring 不可用时该历史账号切换会提示补密，不会拿旧账号密码去登。
# 1 = 20231234|https://portal.example.edu
# 2 = 20231235|https://portal.example.edu

[form]
# 各校 ac_portal 表单差异字段（可选），会覆盖/扩展默认表单 opr=pwdLogin。
# extra_field = value

[response]
# 异校响应词表（可选，逗号分隔）。默认覆盖参考校实测形态；
# 只换词典、判定结构不变。改完用 cnal compat 验证，详见 README「异校适配」。
# success_marks = 成功,登录成功,login_ok
# negative_marks = 未成功,不成功,失败,错误,error,fail
# transient_marks = noauth,not taken,请求异常,空响应,timeout,timed out,无法判定
# hijack_marks = ac_portal,pwdLogin
```
