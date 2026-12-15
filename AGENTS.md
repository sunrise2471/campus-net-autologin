# campus-net-autologin（校园网守护，Go 实现）

工作区级规则见 `../AGENTS.md`（测试门、git 守则、破坏性操作、凭据纪律），此处只写本项目特有的坑。

## 入口与测试

- 主实现目录：`go-cnal/`（Windows 托盘 + 无头 + CLI 三 exe）
- 测试门：`cd go-cnal && go test ./...`
- 入口（源码跑）：`go run ./cmd/cnalw`

## 项目特有的坑

- **探测/登录必须走物理栈**：Windows 在 connect/bind 前用 `IP_UNICAST_IF`/`IPV6_UNICAST_IF` 绑定源 IP 所属接口，校园 DNS 解析后钉 IP；`strict_interface_bind=true` 时绑定失败不得转系统栈发凭据。不要改回朴素 `requests`、仅绑 IP 或系统 DNS——TUN 下曾漏判时段切换。
- **凭据只在 keyring**：真实密码存 Windows 凭据管理器，`config.ini` 只留 `<keyring>` 占位。`config.ini`、`keeper.log*`、`cookies.pkl`、`credentials.json` 均 gitignored，禁止提交真实凭据或内网 IP。
- **文档不得说未发布的话**：改 README 前核对实际发布版本，禁止宣称未复现/未发布能力。异校词表、双栈对端参数（`v6_peer`/`peer_opr`/`peer_path`）须实测再写，留空即关闭。
- **出包走 onedir**：`go-cnal/scripts/` 打包（onedir 非 onefile，降杀毒误报）；`dist/`、`build/` 不入库。

## 路标

- 事故复盘与排查记录（全部保留，按日期）：`go-cnal/docs/2026-11-*.md`
- 有线口认证机制与双通道守护升级方案（2026-11-20 实测）：`docs/superpowers/specs/2026-11-20-wired-port-auth-and-dual-channel-guard.md`
- 异校实测报告模板：`.github/ISSUE_TEMPLATE/compat_report.md`
- 用户文档（中文权威）：`README.md`

<!-- claimrail:begin -->
## claimrail

先跑 `claimrail skill` 读协议（它从安装包自身打印，不依赖本仓库的 node_modules）。
关键决策（高代价/不可逆/用户可见）用 `claimrail card <卡片.json>` 做单页复核；
普通重构/bugfix/测试不加载；设计批次/发布前收口才用 `.claimrail/decisions.json` 跑 `claimrail check`。
命令不存在时：到 claimrail 源码目录 npm link，或用 node 直接跑它的 src/cli.mjs。
<!-- claimrail:end -->
