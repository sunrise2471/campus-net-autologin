# 面板无障碍验收：真 Chrome 375px+粗指针断言交互控件 min-height ≥44px，
# 点主流程，error 即失败，截图落 docs/screenshots/。
# 用法：python -I scripts\panel_a11y_verify.py（需本机 Chrome）
# 面板页由 Go 侧 panelPage() 生成到 docs/screenshots/panel-a11y.html。
# 起本地 HTTP 因面板相对 fetch("/config") 在 about:blank 下会被 Chromium 丢弃。
import http.server
import json
import socketserver
import sys
import threading
from pathlib import Path
sys.path.insert(0, str(Path(__file__).resolve().parent))
from panel_diag_mock import DIAGNOSIS

from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parent.parent
PAGE_FILE = ROOT / "docs" / "screenshots" / "panel-a11y.html"
SHOTS = ROOT / "docs" / "screenshots"

# 回路端点的最小合法应答（真机验收才连真内核）。
BODIES = {
    "/config": {
        "username": "alice", "server": "https://portal.example",
        "free_windows": "23:00-07:00", "auto_reconnect": "true",
        "bind_ip": "", "login_form": "",
    },
    "/accounts": [{"username": "alice", "server": "https://portal.example", "current": True}],
    "/state": {"state": "online", "detail": "在线", "label": "在线",
               "color": "#4f9d63", "v4_src": "10.20.30.40", "v6_src": "",
               "flux": {"used": "2.4G", "quota": "4G", "percent": 60,
                        "has_percent": True, "level": "ok"}},
    "/logs": [],
    "/flux": {},
    "/login": {"ok": True},
    "/rebindv6": {"ok": True},
}

# 常见真实状态：双通道 + 双读数 + 最近动作 + 长路径。420×760 单屏回归用它，
# 不用只含 label/detail 的极简状态（2026-12-13 审查：极简状态掩盖溢出）。
REAL_STATE = {
    "state": "online", "label": "在线", "color": "#4f9d63",
    "detail": "出口受限（观察：大众站 TLS 被重置，等待恢复）",
    "auth_state": "online", "user_path": "broken", "reason_label": "出口受限（观察）",
    "last_action": "自动登录", "last_action_at": "2026-12-13T12:00:00+08:00",
    "v4_src": "172.29.153.208", "v6_src": "2001:250:3003:aa:29:56:d6da:744b",
    "route": "绑定网卡 IP（绑定解析成功（钉 1.1.1.2:443））｜接口绑定 WLAN 2（#9）",
    "extra": {"session_dead": False, "free_mode": False},
    "channels": [
        {"iface": "以太网", "ip": "10.141.53.34", "state": "unauth", "label": "已连接未认证"},
        {"iface": "WLAN 2", "ip": "172.29.153.208", "state": "authed", "label": "已认证"},
    ],
    "unauth_sources": [],
    "flux": {"used": "10.3844G", "quota": "12G", "has_percent": True,
             "percent": 87, "level": "warn"},
    "diagnosis": DIAGNOSIS,
}
ZERO_STATE = dict(REAL_STATE, flux={"used": "0M", "quota": "4G",
                                   "has_percent": True, "percent": 0, "level": "ok"})

# 面板里所有"用户会点/会输入"的元素。CSS 选择器覆盖到每一个，漏一个就是
# 触屏上有一个 28px 的小靶子（intentional-design 绝对标准 ≥44×44）。
INTERACTIVE = [
    "#tab-status", "#tab-settings",
    "#login", "#acct-shortcut", "#flux-btn", "#rebind-btn", "#log-btn",
    "#log-refresh", "#switch", "#save", "#free-add",
    ".free-row .free-del", ".free-row input[type=time]",
    "#f-account", "#f-user", "#f-pass", "#f-server", "#f-bindip",
    "#f-auto", "#f-campus-dns", "#f-interval", "#f-probe-timeout",
    "#f-login-timeout", "#f-probe-ips", "#f-login-page", "#f-user-agent",
    "#f-login-path", "#f-flux-path", "#f-probe-host", "#f-probe-path",
    "#f-net-mode", "#f-login-page-marks",
    "#f-portal-down-wait", "#f-reject-backoff", "#f-transient-backoff",
    "#f-ssl-verify", "#f-success-marks", "#f-negative-marks",
    "#f-transient-marks", "#f-freeze-marks", "#f-login-form",
    "#adv-toggle", "#login-form-adv summary",
]

passed, failed = [], []


def check(name, ok, detail=""):
    (passed if ok else failed).append(name)
    print(("PASS " if ok else "FAIL ") + name + ((" — " + detail) if detail else ""))


class Handler(http.server.BaseHTTPRequestHandler):
    state_body = None  # 测试可在运行中替换 /state 应答

    def log_message(self, *args):
        pass

    def do_GET(self):
        path = self.path.split("?")[0]
        if path in ("/", "/panel"):
            body = PAGE_FILE.read_bytes()
            self.send_response(200)
            self.send_header("Content-Type", "text/html; charset=utf-8")
            self.send_header("Cache-Control", "no-store")
        elif path == "/state" and self.state_body is not None:
            body = json.dumps(self.state_body).encode()
            self.send_response(200)
            self.send_header("Content-Type", "application/json; charset=utf-8")
        elif path in BODIES:
            body = json.dumps(BODIES[path]).encode()
            self.send_response(200)
            self.send_header("Content-Type", "application/json; charset=utf-8")
        else:
            body = b"{}"
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        self.do_GET()


def main():
    if not PAGE_FILE.is_file():
        print("FAIL 面板页未生成：" + str(PAGE_FILE))
        return 1
    SHOTS.mkdir(parents=True, exist_ok=True)

    class Server(socketserver.ThreadingTCPServer):
        allow_reuse_address = True
        daemon_threads = True

    srv = Server(("127.0.0.1", 0), Handler)
    port = srv.server_address[1]
    t = threading.Thread(target=srv.serve_forever, daemon=True)
    t.start()
    url = f"http://127.0.0.1:{port}/panel?token={'a' * 32}"

    try:
        with sync_playwright() as p:
            b = p.chromium.launch(channel="chrome")
            # has_touch 让 (pointer: coarse) 命中，与安卓 WebView 同档。
            pg = b.new_page(viewport={"width": 375, "height": 812},
                            has_touch=True, is_mobile=True)
            errs = []
            pg.on("console", lambda m: errs.append(m.type + ":" + m.text) if m.type == "error" else None)
            pg.on("pageerror", lambda e: errs.append("pageerror:" + str(e)))
            resp = pg.goto(url, wait_until="load", timeout=20000)
            pg.wait_for_timeout(400)
            check("面板文档 200", resp.status == 200, str(resp.status))

            # 打开设置页（懒加载 /config）与日志卡，让隐藏控件进入布局。
            pg.click("#tab-settings")
            pg.wait_for_timeout(400)
            pg.evaluate("document.getElementById('log-card').hidden = false")
            pg.wait_for_timeout(100)

            # 先量后截：full_page 截图会临时扩展视口并重置 pointer 模拟。
            results = pg.evaluate("""(sels) => sels.map(sel => {
                const els = [...document.querySelectorAll(sel)];
                return {sel, count: els.length,
                        heights: els.map(e => getComputedStyle(e).minHeight)};
            })""", INTERACTIVE)
            under, missing = [], []
            for r in results:
                if r["count"] == 0:
                    missing.append(r["sel"])
                    continue
                for h in r["heights"]:
                    v = float(h.replace("px", "")) if h.endswith("px") else 0.0
                    if v < 44:
                        under.append(f'{r["sel"]}={h}')
            check("所有交互控件粗指针下 min-height ≥44px",
                  not under and not missing,
                  ("不足: " + ", ".join(under) + "; ") if under else "" +
                  ("缺失: " + ", ".join(missing) if missing else ""))

            # 异校 ac_portal 族差异键必须能在面板里配齐（不改 ini）：6 个控件
            # 存在，且选路模式下拉正好是 auto/bound/system 三档。
            portal = pg.evaluate("""() => {
                const ids = ['f-login-path', 'f-flux-path', 'f-probe-host',
                             'f-probe-path', 'f-net-mode', 'f-login-page-marks'];
                const sel = document.getElementById('f-net-mode');
                return {missing: ids.filter(id => !document.getElementById(id)),
                        modes: sel ? [...sel.options].map(o => o.value) : null};
            }""")
            check("异校端点/选路 6 个控件齐全", not portal["missing"], str(portal))
            check("选路模式下拉含 auto/bound/system 三档",
                  portal["modes"] == ["auto", "bound", "system"], str(portal))

            # 窄屏真实数据：免认证时段行的「删除」按钮不得被挤成竖排两行。
            # 375px 视口下卡片内宽 327px，两个固定 108px 的 time 输入会把
            # 按钮压到 ~40px，标签碎成「删/除」——最小高度达标但文字不可用。
            delBtn = pg.evaluate("""() => {
                const b = document.querySelector('.free-row .free-del');
                if (!b) return null;
                const s = getComputedStyle(b);
                const r = b.getBoundingClientRect();
                // 用单字宽度判断：换行时文字高度 ~2 行，按钮仍只有一行高。
                return {width: r.width, height: r.height,
                        whiteSpace: s.whiteSpace, scrollH: b.scrollHeight,
                        clientH: b.clientHeight};
            }""")
            check("免认证时段「删除」按钮标签不换行",
                  delBtn is not None and delBtn["whiteSpace"] == "nowrap" and
                  delBtn["width"] >= 44 and delBtn["height"] >= 44,
                  str(delBtn))
            # full_page 截图会临时扩展视口并重置 pointer 模拟，必须放在所有
            # computed 测量之后（此前曾因此把 44px 误读成 28px）。
            pg.screenshot(path=str(SHOTS / "panel-a11y-settings.png"), full_page=True)

            # 禁用态：#free-add 在 /config 读不到时会 disabled；这里手动置一
            # 个已知的禁用按钮，回读 hover 前后边框色与 cursor。悬停不得给出
            # "可点" 暗示，cursor 也不得是 pointer。
            disabled = pg.evaluate("""() => {
                const b = document.getElementById('free-add');
                b.disabled = true;
                const base = getComputedStyle(b);
                const before = {border: base.borderColor, cursor: base.cursor};
                return before;
            }""")
            pg.hover("#free-add")
            hovered = pg.evaluate("""() => {
                const s = getComputedStyle(document.getElementById('free-add'));
                return {border: s.borderColor, cursor: s.cursor};
            }""")
            check("禁用按钮 hover 不给出可点暗示",
                  hovered["border"] == disabled["border"] and hovered["cursor"] != "pointer",
                  f'base={disabled} hover={hovered}')

            # 真实数据与空态：账号名塞超长串、日志端点返回空数组，点一遍
            # 主要流程，断言没有横向溢出、空态不是一片空白、控制台无 error。
            pg.evaluate("""() => {
                document.getElementById('f-user').value =
                    'alice'.repeat(40) + '@very-long-campus-domain.example.edu.cn';
                document.getElementById('f-server').value =
                    'https://' + 'portal'.repeat(30) + '.example.edu.cn/ac_portal/login.php';
            }""")
            pg.click("#tab-status")
            # 首屏「切账号」捷径：状态页直接跳设置页并聚焦历史账号选择器。
            pg.click("#acct-shortcut")
            pg.wait_for_timeout(100)
            shortcut = pg.evaluate("""() => ({
                settingsVisible: !document.getElementById('view-settings').hidden,
                focused: document.activeElement && document.activeElement.id,
            })""")
            check("首屏切账号捷径跳到设置并聚焦账号选择器",
                  shortcut["settingsVisible"] and shortcut["focused"] == "f-account",
                  str(shortcut))
            pg.click("#tab-status")
            pg.click("#flux-btn")
            pg.wait_for_timeout(200)
            pg.click("#log-btn")
            pg.wait_for_timeout(200)
            pg.click("#log-refresh")
            pg.wait_for_timeout(200)
            flow = pg.evaluate("""() => ({
                overflow: document.documentElement.scrollWidth > window.innerWidth + 1,
                logEmpty: document.getElementById('log-view').textContent.trim().length,
                logPlaceholder: document.getElementById('log-view').textContent.includes('暂无') ||
                                document.getElementById('log-view').textContent.length > 0,
                flux: document.getElementById('flux').textContent.trim(),
                fluxCard: document.getElementById('flux-percent').textContent.trim(),
                fluxBar: document.getElementById('flux-bar').style.width,
            })""")
            check("长串/空数据下无横向溢出", not flow["overflow"], str(flow))
            check("空日志不是无提示的空白", flow["logPlaceholder"], str(flow))
            check("流量卡片从 /state 渲染百分比", flow["fluxCard"] == "60%", str(flow))
            check("流量进度条宽度按百分比", flow["fluxBar"] == "60%", str(flow))
            pg.screenshot(path=str(SHOTS / "panel-a11y-flow.png"), full_page=True)

            # 绝对标准：键盘可达控件有可见 focus 指示器。必须用真实键盘 Tab
            # 触发 :focus-visible（脚本 .focus() 不命中该伪类，会假报红）。
            pg.evaluate("document.activeElement.blur()")
            focus = None
            for _ in range(6):
                pg.keyboard.press("Tab")
                f = pg.evaluate("""() => {
                    const e = document.activeElement;
                    const s = getComputedStyle(e);
                    return {tag: e.tagName, id: e.id,
                            outline: s.outlineStyle, width: s.outlineWidth};
                }""")
                if f["tag"] == "BUTTON":
                    focus = f
                    break
            check("键盘 Tab 后 focus 有可见指示器",
                  focus is not None and focus["outline"] != "none" and focus["width"] != "0px",
                  str(focus))

            pg.emulate_media(reduced_motion="reduce")
            motion = pg.evaluate("""() => ({
                reduced: matchMedia('(prefers-reduced-motion: reduce)').matches,
                transitions: [...document.querySelectorAll('*')]
                    .filter(e => getComputedStyle(e).transitionDuration !== '0s').length,
            })""")
            check("reduced-motion 下无残留过渡", motion["reduced"] and motion["transitions"] == 0,
                  str(motion))

            # 三档宽度：布局重组而不是等比缩小；任何一档都不许横向溢出。
            widths = {}
            for w in (375, 768, 1280):
                pg.set_viewport_size({"width": w, "height": 900})
                pg.wait_for_timeout(80)
                widths[w] = pg.evaluate("""() => ({
                    overflow: document.documentElement.scrollWidth > window.innerWidth + 1,
                    card: document.querySelector('.card').getBoundingClientRect().width,
                })""")
            check("375/768/1280 三档均无横向溢出且卡片收在 480px 内",
                  all(not v["overflow"] and v["card"] <= 481 for v in widths.values()),
                  str(widths))

            # 420×760（WebView2 固定窗口）+ 常见真实状态：状态页必须单屏。
            Handler.state_body = REAL_STATE
            pg420 = b.new_page(viewport={"width": 420, "height": 760})
            pg420.goto(url, wait_until="load", timeout=20000)
            pg420.wait_for_timeout(700)
            single = pg420.evaluate("""() => ({
                scroll: document.documentElement.scrollHeight,
                percent: document.getElementById('flux-percent').textContent.trim(),
                now: document.getElementById('flux-track').getAttribute('aria-valuenow')})""")
            check("420×760 真实状态页单屏", single["scroll"] <= 760, str(single))
            check("87% 进度条读数为 87%", single["percent"] == "87%" and single["now"] == "87", str(single))
            diag = pg420.evaluate("""() => ["link","auth","egress","service"].map(
                id => document.getElementById('layer-' + id).textContent.trim())""")
            check("五层诊断按契约渲染", ["正常" in diag[0], "正常" in diag[1],
                "异常" in diag[2] and "等待恢复" in diag[2], "未知" in diag[3]] == [True]*4, str(diag))
            pg420.screenshot(path=str(SHOTS / "panel-420.png"))

            # 0% 是有效值：旧内核 omitempty 会省掉 percent，面板必须显示 0% 而不是 NaN。
            Handler.state_body = ZERO_STATE
            pg0 = b.new_page(viewport={"width": 420, "height": 760})
            pg0.goto(url, wait_until="load", timeout=20000)
            pg0.wait_for_timeout(700)
            zero = pg0.evaluate("""() => ({
                percent: document.getElementById('flux-percent').textContent.trim(),
                now: document.getElementById('flux-track').getAttribute('aria-valuenow'),
            })""")
            check("0% 流量显示 0% 且 aria-valuenow=0",
                  zero["percent"] == "0%" and zero["now"] == "0", str(zero))

            # 首跑模式：运行期卡片与 tabs 必须真的 display:none（hidden 不得被
            # .actions/.tabs 的 display 覆盖），状态卡要拉到 /state 显示「在线」。
            Handler.state_body = REAL_STATE
            pgs = b.new_page(viewport={"width": 420, "height": 760})
            pgs.goto(url + "&setup=1", wait_until="load", timeout=20000)
            pgs.wait_for_timeout(700)
            setup = pgs.evaluate("""() => ({
                tabs: getComputedStyle(document.getElementById('tabs')).display,
                actions: getComputedStyle(document.getElementById('actions-card')).display,
                flux: getComputedStyle(document.getElementById('flux-card')).display,
                network: getComputedStyle(document.getElementById('group-network')).display,
                advanced: getComputedStyle(document.getElementById('group-advanced')).display,
                label: document.getElementById('label').textContent.trim(),
            })""")
            check("首跑模式隐藏 tabs/动作/流量/网络组",
                  setup["tabs"] == "none" and setup["actions"] == "none" and
                  setup["flux"] == "none" and setup["network"] == "none", str(setup))
            # 高级区（含新增的 6 个异校控件）首跑仍整体隐藏：端点由探测/默认补，
            # 不给首跑用户暴露未确认的校事实。
            check("首跑模式隐藏高级设置区", setup["advanced"] == "none", str(setup))
            check("首跑模式状态卡已读取 /state", setup["label"] == "在线", str(setup))

            check("真浏览器控制台无 error", not errs, "; ".join(errs[:3]))
            b.close()
    finally:
        srv.shutdown()

    print(f"\n{len(passed)} passed, {len(failed)} failed")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
