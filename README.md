# campus-net-autologin

**ac_portal 系校园网自动掉线检测与自动重连守护（Windows 托盘常驻）**

掉线后 ≤6 秒自动补登录，全程无感，彻底告别"填好账号密码还要手动点一次登录"。
默认配置为汕头大学（`a.stu.edu.cn`），其他 ac_portal 学校改 `config.ini` 即用。

> 🇬🇧 [English quick start](#english)

---

## 为什么需要它

使用校园网时最常见的三个烦：

1. **偶尔掉线，要重开浏览器手动登录**——计费系统会话老化/设备互踢
2. **买了流量包后必掉一次**——计费档案切换时服务端主动终止会话
3. **挂着代理/加速器时掉线后应用瘫几分钟**——中间层缓存了死连接和旧状态

本工具的答案：**把恢复时间压缩到秒级 + 恢复后主动唤醒代理内核**。

| 能解决 | 说明 |
|---|---|
| ✅ 掉线后手动重登 | 自动补发登录请求，不经过浏览器 |
| ✅ 掉线了你不知道 | 后台 3 秒一探（可调 1~300 秒），托盘颜色随时可见状态 |
| ✅ 代理/加速器慢恢复 | 恢复成功后自动通知 mihomo 内核清理 fake-ip 缓存与死连接 |
| ⚠️ 服务端踢人本身 | 无法阻止服务端踢你，但 3 秒内自动恢复，体感即"无感" |
| ⚠️ 4 设备 MAC 互踢 | 莫名其妙被踢时先去认证页查绑定设备，解绑闲置设备 |
| ❌ 手机端 | v1 不做；README 给安卓思路指引 |

✅/⚠️/❌ 表述均对应"服务端踢人无法从客户端阻止"这一物理事实，不承诺做不到的事。

---

## 原理

```mermaid
sequenceDiagram
    participant K as keeper(本工具)
    participant A as 认证服务器(ac_portal)
    participant C as Clash 内核(mihomo)
    K->>A: 每 3 秒 GET generate_204
    alt 探测通过
        A-->>K: 204 在线(不动)
    else 探测失败
        K->>A: 确认认证服务器存活
        K->>A: POST login.php 补登录
        A-->>K: ret_code=0 成功
        K->>C: flush fake-ip + 清理死连接
    end
```

**三层防误判**：公网探测失败 ≠ 掉线（可能是探测目标抖动），所以：
1. 公网 204 探测失败 → 2. 确认认证服务器活着 → 3. 才发登录，登录响应再校验。

登录被拒（**额度用尽/密码错误**）→ 解析服务端原因 → 退避 10 分钟，探测照跑不空转；
早上免费时段结束需要重新认证时，同样自动处理。

---

## 适用范围自查

登录页满足以下任一特征即适用：

- 认证页 URL 含 `/ac_portal/`（华为系门户，汕头大学 `http://1.1.1.2` 或 `a.stu.edu.cn`）
- 登录接口为 `{server}/ac_portal/login.php`，表单字段含 `opr=pwdLogin`

不是这类门户（深澜/Dr.COM 等）？改 `config.ini` 的 `server`、必要时加 `[form]` 差异字段，协议不匹配的请另寻工具。

---

## 快速开始

要求：Python 3.10+（Windows 10/11 或 Linux）。

```bash
pip install -r requirements.txt
python keeper.py        # 首次运行引导填账号，生成 config.ini
```

托盘图标：🟢 在线 / 🟠 掉线或认证服务器不可达 / 🔴 登录被拒（额度/密码）。
右键菜单：**立即检测重连 / 查流量 / 打开认证页 / 查看日志 / 退出**。

**开机自启（Windows）**：
```bash
schtasks /Create /TN "campus-net-autologin" /SC ONLOGON /TR "\"pythonw.exe路径\" \"keeper.py路径\"" /F
```
（把两个路径换成你的实际路径；`pythonw.exe` 无窗口运行）

**开机自启（Linux）**：仓库提供 `keeper.service` 模板（见下文），或写入 crontab `@reboot`。

---

## 配置说明（config.ini）

```ini
[keeper]
server = https://a.sample-edu.cn        # 认证服务器，汕大默认 https://a.stu.edu.cn
username = 你的账号
password = 你的密码
probe_url = http://connect.rom.miui.com/generate_204
probe_timeout = 3                        # 探测超时秒数（1~15）
interval = 3                             # 探测周期秒数（钳制 1~300）
reject_backoff = 600                     # 登录被拒（密码/额度类硬错误）退避秒数（60~86400）
transient_backoff = 30                   # 瞬态错误（时段切换竞态等）短退避秒数（5~600）
portal_down_wait = 30                    # 认证服务器不可达时等待秒数（5~600）
ssl_verify = false                       # 自签证书门户保持 false
bind_ip =                                # 高级：绑定物理网卡 IP（TUN 下勿用，实测反而失败）
clash_api_url =                          # mihomo 外部控制器，如 http://127.0.0.1:9090
clash_api_secret =                       # 外部控制器密钥（没设留空）

[form]
# 各校表单差异字段（可选）。汕大无需此节。
# extra_field = value
```

---

## 代理与加速器共存

keeper 自身与代理软件**正交**（探测/登录走直连路径，已实测在 FlClash TUN 下正常）：

- **TUN 模式**：实测 `a.stu.edu.cn` 经 TUN DIRECT 规则可达；
  **坑**：IP 直连 `1.1.1.2` 会被代理到真 Cloudflare——本工具全程用域名，不踩此坑
- **系统代理模式**：`trust_env=False`，不受影响
- **Clash API 联动**：恢复成功后自动调 mihomo API 清理 fake-ip 缓存与死连接，
  让代理侧应用秒级恢复（FlClash/Clash Verge/CFW 通用，配置 `clash_api_url` 即启用）
- **游戏加速器（UU/雷神等）**：闭源黑盒无接口，无软件干预点；3 秒断网窗口通常吃不掉
  加速器心跳周期，恢复快一个数量级；个别仍瘫的应用重开加速器即可（README 诚实边界）
- **进阶**：bind_ip 逃生口与网络事件戳思路见 FAQ

---

## 常见问题

**Q：为什么是"3 秒"这么激进？**
A：TCP 重传机制下，3~6 秒窗口内大部分在途连接能靠重传存活；游戏加速器的心跳周期
（5~15 秒）吃不掉 3 秒窗口，掉线→恢复对加速器几乎无感。interval 钳制 1~300 秒防呆。
掉线态每周期实发 2 个请求（204 探测 + 门户确认）；登录尝试独立节流
（被拒退避 10 分钟 + "登录成功但探测仍失败"连续 3 次熔断），不会轰炸门户。

**Q：改了 config.ini 怎么不生效？**
A：配置只在启动时读取，改完需退出托盘重开。

**Q：莫名被踢？**
A：学校限 4 个 MAC 地址绑定，去认证页自助服务解绑闲置设备；手机关随机 MAC。

**Q：登录被拒（额度/余额类错误）后一直红点？**
A：这是设计行为——退避 10 分钟避免空转；买好流量包后在托盘点"立即检测重连"。

**Q：挂代理后脚本连不上认证服务器？**
A：确认代理分流规则中校园网认证域名为 DIRECT（Clash 系默认"绕过大陆"一般已满足）；
TUN 全局模式下需把认证域名/网段加入绕过规则。

---

## 安全说明

- 账号密码**明文**存于本地 `config.ini`，请勿提交仓库或外传（已列入 .gitignore）
- 不绕过任何计费限制，仅自动化你本人账号的正常登录动作
- 开机自启如用任务计划程序，建议勾选"只在用户登录时运行"

---

## 致谢

- [STUnet_connect](https://github.com/xuzhihaoup/STUnet_connect) —— 汕大接口验证与协议参考

## License

MIT

---

## English

**campus-net-autologin** keeps you online on `ac_portal`-based campus networks
(Huawei-style portals, e.g. Shantou University). It probes every 3 seconds,
re-authenticates automatically within seconds after a drop, and notifies the
mihomo (Clash) core to flush stale fake-ip/connections after recovery.

```bash
pip install -r requirements.txt
python keeper.py   # interactive first run, writes config.ini
```

MIT License. Chinese documentation above is authoritative.