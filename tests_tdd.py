# -*- coding: utf-8 -*-
"""TDD 循环测试：行为级，经公共接口（不 mock 内部件）。

python -I tests_tdd.py   → 全绿 = 产品行为契约成立
"""
import importlib
import subprocess
import sys
import os
from pathlib import Path

ROOT = Path(__file__).resolve().parent
sys.path.insert(0, str(ROOT))
sys.path.insert(0, str(ROOT / "shell"))

PASS = []
FAIL = []


def check(name, fn):
    try:
        fn()
        PASS.append(name)
        print(f"  PASS {name}")
    except Exception as exc:  # noqa: BLE001
        FAIL.append((name, exc))
        print(f"  FAIL {name}: {exc.__class__.__name__}: {exc}")


print("== 循环1：单实例入口 ==")


def t1_single_entry_module():
    """入口模块 app_main 存在且提供 main()——启动只此一个。"""
    mod = importlib.import_module("app_main")
    assert callable(mod.main), "app_main.main 应可调用"


def t1_entry_wires_tray_and_panel_and_keeper():
    """入口的装配函数把 keeper/托盘/面板接在同一进程。"""
    mod = importlib.import_module("app_main")
    assert hasattr(mod, "assemble"), "应有 assemble() 装配函数"


check("app_main 存在且有 main()", t1_single_entry_module)
check("app_main 有 assemble 装配", t1_entry_wires_tray_and_panel_and_keeper)

print("== 循环2：开机自启开关 ==")


def t2_autostart_module():
    """autostart 模块提供 is_enabled/register/unregister 三操作。"""
    mod = importlib.import_module("autostart")
    assert callable(mod.is_enabled) and callable(mod.register) \
        and callable(mod.unregister), "三操作应可调用"


def t2_autostart_roundtrip():
    """注册→命令指向 app_main→is_enabled 真→注销→假（验证命令正确性非仅存在）。"""
    import autostart
    autostart.unregister()  # 先清场
    try:
        assert autostart.register(), "注册应成功"
        assert autostart.is_enabled(), "注册后应查询到"
        cmd = autostart.current_command()
        assert "app_main.py" in cmd or getattr(autostart.sys, "frozen", False), f"命令须指向入口，实际: {cmd}"
        assert '"' in cmd, f"路径须加引号防空格，实际: {cmd}"
    finally:
        autostart.unregister()
    assert not autostart.is_enabled(), "注销后不应再查询到"


check("autostart 三操作接口", t2_autostart_module)
check("注册/注销往返（真实 schtasks）", t2_autostart_roundtrip)

print("== 循环3：托盘菜单集成 ==")


def t3_tray_menu_items():
    """托盘菜单含：立即重连/查流量/打开认证页/查看日志/开机自启/退出。"""
    from keeper import DEFAULTS, Keeper, Tray
    cfg = dict(DEFAULTS)
    cfg.update({"username": "smoke", "password": "smoke"})
    k = Keeper(cfg)
    tray = Tray(k)
    labels = [str(getattr(it, "text", it)) for it in tray.icon.menu]
    for want in ("立即检测重连", "查流量", "打开认证页", "查看日志", "开机自启", "退出"):
        assert any(want in lab for lab in labels), f"菜单缺 {want}，实际 {labels}"
    tray.icon.stop()


def t3_tray_panel_optional():
    """传入 on_open_panel 时，菜单出现"打开面板"（单进程装配需要）。"""
    from keeper import DEFAULTS, Keeper, Tray
    cfg = dict(DEFAULTS)
    cfg.update({"username": "smoke", "password": "smoke"})
    k = Keeper(cfg)
    called = []
    tray = Tray(k, on_open_panel=lambda: called.append(1))
    labels = [str(getattr(it, "text", it)) for it in tray.icon.menu]
    assert any("打开面板" in lab for lab in labels), labels
    tray.icon.stop()


check("托盘六项菜单齐备", t3_tray_menu_items)
check("面板回调可注入", t3_tray_panel_optional)

print("== 循环4：README 与代码一致 ==")

from keeper import DEFAULTS as _DEF


def t4_readme_documents_every_config():
    """DEFAULTS 里每个配置键都必须在 README 出现（文档不欠账）。"""
    readme = (ROOT / "README.md").read_text(encoding="utf-8")
    missing = [k for k in _DEF if k not in readme]
    assert not missing, f"README 缺配置项说明: {missing}"


def t4_readme_no_stale_config():
    """已废除的 probe_url 不得残留在 README（防用户照旧文档配错）。"""
    readme = (ROOT / "README.md").read_text(encoding="utf-8")
    assert "probe_url =" not in readme, "README 仍推荐已废除的 probe_url 配置"


def t4_readme_covers_new_architecture():
    """核心新机制必须在 README：物理栈、L2 观察、keyring、自启。"""
    readme = (ROOT / "README.md").read_text(encoding="utf-8")
    for concept in ("物理栈", "L2", "keyring", "开机自启"):
        assert concept in readme, f"README 缺机制说明: {concept}"


check("README 覆盖全部配置项", t4_readme_documents_every_config)
check("README 无过时配置", t4_readme_no_stale_config)
check("README 覆盖新架构", t4_readme_covers_new_architecture)

print("== 循环5：首配向导行为 ==")
import builtins
import tempfile
import keeper as _km


def _with_temp_config(fn):
    """把 CONFIG_FILE 指向临时目录执行 fn（隔离真实配置，测公共行为）。"""
    tmp = Path(tempfile.mkdtemp()) / "config.ini"
    old = _km.CONFIG_FILE
    _km.CONFIG_FILE = tmp
    try:
        return fn(tmp)
    finally:
        _km.CONFIG_FILE = old


def t5_wizard_generates_config():
    """无配置 + 有终端：引导输入账号密码 → 生成 config.ini 并返回含凭据的 cfg。"""
    def run(tmp):
        inputs = iter(["myuser", "mypass"])
        old_in, old_gp = builtins.input, _km.getpass.getpass
        builtins.input = lambda *a: next(inputs)
        _km.getpass.getpass = lambda *a: next(inputs)
        try:
            cfg = _km.ensure_config(_km.load_config())
        finally:
            builtins.input, _km.getpass.getpass = old_in, old_gp
        assert cfg and cfg["username"] == "myuser"
        assert tmp.is_file(), "应生成 config.ini"
        return cfg
    _with_temp_config(run)


def t5_wizard_headless_guides():
    """无配置 + 无终端（pythonw）：返回 None 且日志指引手动运行，不崩溃。"""
    def run(tmp):
        old_stdin = _km.sys.stdin
        class _NoTTY:
            def isatty(self): return False
        _km.sys.stdin = _NoTTY()
        try:
            cfg = _km.ensure_config(_km.load_config())
        finally:
            _km.sys.stdin = old_stdin
        assert cfg is None, "无终端应返回 None 而非崩溃"
    _with_temp_config(run)


def t5_existing_config_missing_password_reports():
    """已有 config 但缺密码：返回 None 提示编辑，不覆盖已有文件。"""
    def run(tmp):
        tmp.write_text("[keeper]\nusername = u\npassword =\n", encoding="utf-8")
        cfg = _km.ensure_config(_km.load_config())
        assert cfg is None
        assert "username = u" in tmp.read_text(encoding="utf-8"), "不应覆盖已有配置"
    _with_temp_config(run)


check("向导：引导生成配置", t5_wizard_generates_config)
check("向导：无终端优雅退出", t5_wizard_headless_guides)
check("向导：缺密码不覆盖已有", t5_existing_config_missing_password_reports)

print("== 循环6：exe 出包脚本 ==")


def t6_build_command_anti_false_positive():
    """出包命令含防误报关键项：onedir（非 onefile）、windowed、显式入口。"""
    import build_exe
    cmd = build_exe.build_command()
    joined = " ".join(cmd)
    assert "--onedir" in joined and "--onefile" not in joined, "须 onedir（onefile 更易报毒）"
    assert "--noconsole" in joined or "--windowed" in joined, "须窗口化（无黑框）"
    assert "app_main.py" in joined, "入口须为 app_main"
    assert "--name" in cmd, "须显式命名"


def t6_build_command_no_shell_injection():
    """命令是参数列表（无 shell 字符串拼接）。"""
    import build_exe
    cmd = build_exe.build_command()
    assert isinstance(cmd, list) and all(isinstance(x, str) for x in cmd)


check("出包命令含防误报措施", t6_build_command_anti_false_positive)
check("出包命令为参数列表", t6_build_command_no_shell_injection)

print("== 循环7：单实例 OS 锁（强杀可重夺）==")


def t7_lock_is_exclusive_across_processes():
    """子进程持锁期间，本进程 acquire 应失败；子进程被强杀后应能重夺。

    用临时目录隔离锁路径（避免与在岗的真实实例冲突）。
    """
    import time
    tmpdir = Path(tempfile.mkdtemp())
    old_base = _km.BASE_DIR
    _km.BASE_DIR = tmpdir
    holder = subprocess.Popen(
        [sys.executable, "-c",
         "import sys, tempfile; from pathlib import Path; sys.path.insert(0, %r); "
         "import keeper; keeper.BASE_DIR = Path(%r); "
         "assert keeper.acquire_single_instance(); "
         "import time; time.sleep(60)" % (str(ROOT), str(tmpdir))],
        stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    try:
        time.sleep(1.5)  # 等子进程拿到锁
        _km._lock_fh = None
        got_while_alive = _km.acquire_single_instance()
        if _km._lock_fh:
            _km._lock_fh.close(); _km._lock_fh = None
        holder.kill(); holder.wait(timeout=10)
        time.sleep(0.5)
        got_after_kill = _km.acquire_single_instance()
        if _km._lock_fh:
            _km._lock_fh.close(); _km._lock_fh = None
    finally:
        _km.BASE_DIR = old_base
        holder.kill()
    assert got_while_alive is False, "子进程持锁时不应抢到"
    assert got_after_kill is True, "强杀后锁应被 OS 释放、可重夺"


check("单实例锁跨进程互斥 + 强杀可重夺", t7_lock_is_exclusive_across_processes)

print("== 循环8：面板↔内核 接口契约 ==")


def t8_facade_satisfies_kernel_protocol():
    """KeeperFacade 必须提供 Shell 实际调用的全部 Kernel 方法。"""
    import app_main
    cfg = dict(_km.DEFAULTS)
    cfg.update({"username": "smoke", "password": "smoke"})
    k = _km.Keeper(cfg)
    f = app_main.KeeperFacade(k)
    for meth in ("snapshot", "force_reconnect", "fetch_flux",
                 "on_change", "test_credentials", "save_credentials"):
        assert hasattr(f, meth) and callable(getattr(f, meth)), f"缺 {meth}"
    assert f.needs_setup is False
    snap = f.snapshot()
    assert snap["state"] in ("online", "offline", "portal_down", "rejected", "starting")
    assert "interval" in snap and "reject_remaining" in snap


check("KeeperFacade 满足 Kernel 协议", t8_facade_satisfies_kernel_protocol)

print("== 循环9：向导保存→凭据就绪→可启动 ==")


def t9_setup_facade_enables_startup():
    """SetupFacade 保存后，_effective_config 应判 ready（向导→守护启动链，审查 P0-2）。"""
    import app_main
    tmp = Path(tempfile.mkdtemp()) / "config.ini"
    old_cfg = _km.CONFIG_FILE
    _km.CONFIG_FILE = tmp
    test_user = "__t9_probe__"
    try:
        # 保存前：无配置 → 未就绪
        _, ready_before = app_main._effective_config()
        assert ready_before is False, "空配置应判未就绪"
        # SetupFacade 写配置（密码进 keyring，ini 存占位）
        app_main.SetupFacade().save_credentials(test_user, "pw", "https://a.stu.edu.cn")
        # 保存后：keyring 有密码 → 就绪
        _, ready_after = app_main._effective_config()
        assert ready_after is True, "向导保存后应判就绪（可启动守护）"
    finally:
        _km.CONFIG_FILE = old_cfg
        try:
            import keyring
            keyring.delete_password("campus-net-autologin", test_user)
        except Exception:  # noqa: BLE001
            pass


def t9_probe_login_no_mutation():
    """probe_login 是一次性探针：不产生运行中 keeper，也不留 session（审查 P0-3/P1-16）。"""
    import keeper as _k
    # 用假凭据走真实服务器（预期被拒），验证返回契约且不抛
    ok, msg = _k.Keeper.probe_login("https://a.stu.edu.cn", "__nope__", "__nope__")
    assert isinstance(ok, bool) and isinstance(msg, str)
    assert ok is False, "假凭据不应成功"


check("向导保存→就绪→可启动", t9_setup_facade_enables_startup)
check("probe_login 一次性探针契约", t9_probe_login_no_mutation)

print("== 循环10：辅助窗口宿主 Desk（托盘与面板共用同一实现）==")


def _wait_for(pred, timeout=10.0, step=0.05):
    """轮询等待条件成立；超时抛 AssertionError（供 UI 异步行为断言）。"""
    import time
    deadline = time.time() + timeout
    while time.time() < deadline:
        if pred():
            return True
        time.sleep(step)
    return False


def t10_desk_flux_shows_dialog_with_kernel_data():
    """Desk 收到查流量请求 → 弹出'流量信息'窗口，内容来自 kernel.fetch_flux。"""
    from shell.desk import Desk

    class FakeKernel:
        def fetch_flux(self):
            return {"已用流量": "1.2 GB", "剩余流量": "2.8 GB"}

    desk = Desk()
    desk.start()
    try:
        desk.post("flux", kernel=FakeKernel())
        ok = _wait_for(lambda: desk.flux_window is not None
                       and desk.flux_window.has_result())
        assert ok, "查流量后应出现流量信息窗口"
        text = desk.flux_window.content()
        assert "流量信息" in desk.flux_window.title(), desk.flux_window.title()
        assert "1.2 GB" in text, text
    finally:
        desk.stop()


def t10_desk_log_window_shows_tail():
    """Desk 收到查看日志请求 → 打开日志窗，展示日志尾部若干行。"""
    import tempfile
    from shell.desk import Desk

    tmp = Path(tempfile.mkdtemp()) / "keeper.log"
    tmp.write_text("\n".join(f"line{i}" for i in range(1000)), encoding="utf-8")

    desk = Desk()
    desk.start()
    try:
        desk.post("log", path=tmp)
        ok = _wait_for(lambda: desk.log_window is not None, timeout=20.0)
        assert ok, "查看日志应打开日志窗"
        ok = _wait_for(lambda: "line999" in desk.log_window.content(), timeout=10.0)
        assert ok, desk.log_window.content()[:200]
        assert "line500" not in desk.log_window.content(), "只应显示尾部若干行"
    finally:
        desk.stop()


def t10_log_window_smart_follow():
    """智能跟随：用户往上翻历史时，自动刷新不把他拽回底部；回到底部恢复跟随。"""
    import tempfile
    import tkinter as tk
    from shell.windows import LogWindow

    tmp = Path(tempfile.mkdtemp()) / "keeper.log"
    tmp.write_text("\n".join(f"line{i}" for i in range(300)), encoding="utf-8")
    root = tk.Tk()
    root.withdraw()
    win = None
    try:
        win = LogWindow(root, tmp)
        win.attributes("-alpha", 0.0)  # 映射获得真实几何但不闪现（withdrawn 无分配）
        win.update()
        # 打开必须停在最新（底部）——see() 在映射前会被 Tk 丢弃，须 MapEvent 后补
        assert win._at_bottom(), "日志窗打开应停在最新行"
        # 定位到底部 = 跟随态
        win._text.yview_moveto(1.0)
        win.update()
        assert win._at_bottom(), "视图移到底部应为跟随态"
        # 用户翻到顶部（模拟滚轮上翻）
        win._text.yview_moveto(0.0)
        win.update()
        # 追加新行并刷新：视图必须仍停在顶部，不被拽回
        with tmp.open("a", encoding="utf-8") as fh:
            fh.write("\nbrand_new_tail")
        win.refresh()
        win.update()
        assert not win._at_bottom(), "翻历史期间刷新不应把用户拽回底部"
        assert "brand_new_tail" in win.content(), "新行应已写入文本区"
        # 用户自己回到底部 → 恢复跟随
        win._text.yview_moveto(1.0)
        win.update()
        assert win._at_bottom(), "回到底部应恢复跟随"
        with tmp.open("a", encoding="utf-8") as fh:
            fh.write("\nanother_tail")
        win.refresh()
        win.update()
        assert "another_tail" in win.content() and win._at_bottom()
    finally:
        if win is not None:
            win.destroy()
        root.destroy()


def t10_desk_flux_failure_shows_error():
    """查流量抛异常 → 窗口里给出错误文案，不静默失败。"""
    from shell.desk import Desk

    class BoomKernel:
        def fetch_flux(self):
            raise RuntimeError("门户不可达")

    desk = Desk()
    desk.start()
    try:
        desk.post("flux", kernel=BoomKernel())
        ok = _wait_for(lambda: desk.flux_window is not None
                       and desk.flux_window.has_result())
        assert ok, "查流量失败也应给用户一个窗口"
        assert "门户不可达" in desk.flux_window.content(), desk.flux_window.content()
    finally:
        desk.stop()


check("Desk 查流量→流量信息窗口", t10_desk_flux_shows_dialog_with_kernel_data)
check("Desk 查看日志→日志窗（尾部）", t10_desk_log_window_shows_tail)
check("日志窗智能跟随（翻历史不拽回）", t10_log_window_smart_follow)
check("Desk 查流量失败→错误可见", t10_desk_flux_failure_shows_error)

print("== 循环11：托盘动作与面板共用同一入口 ==")


def t11_tray_flux_and_log_use_injected_callbacks():
    """托盘'查流量/查看日志'必须走注入的回调（不再自弹气泡/拉记事本）。"""
    from keeper import DEFAULTS, Keeper, Tray
    cfg = dict(DEFAULTS)
    cfg.update({"username": "smoke", "password": "smoke"})
    k = Keeper(cfg)
    seen = []
    tray = Tray(k, on_open_panel=lambda: None,
                on_flux=lambda: seen.append("flux"),
                on_log=lambda: seen.append("log"))
    labels = {str(getattr(it, "text", it)): it for it in tray.icon.menu}
    for want, expect in (("查流量", "flux"), ("查看日志", "log")):
        item = next(it for lab, it in labels.items() if want in lab)
        item(None)  # pystray 公共激活接口：__call__(icon) → action(icon, item)
        assert expect in seen, f"{want} 应触发 {expect} 回调，实际 {seen}"
    tray.icon.stop()


def t11_tray_flux_does_not_fetch_itself():
    """托盘不再自己发气泡：fetch_flux 由宿主统一调用（托盘内不应触发网络请求）。"""
    from keeper import DEFAULTS, Keeper, Tray
    cfg = dict(DEFAULTS)
    cfg.update({"username": "smoke", "password": "smoke"})
    k = Keeper(cfg)

    def boom():
        raise AssertionError("托盘不应直接查流量")

    k.fetch_flux = boom
    tray = Tray(k, on_open_panel=lambda: None,
                on_flux=lambda: None, on_log=lambda: None)
    item = next(it for it in tray.icon.menu if "查流量" in str(getattr(it, "text", it)))
    item(None)   # 不应抛错
    tray.icon.stop()


def t11_panel_flux_button_uses_same_desk():
    """面板'查流量'按钮与托盘走同一个 Desk（界面一致的唯一来源）。"""
    import shell.app as app_mod
    from shell.app import Shell
    from shell.desk import Desk

    class FakeKernel:
        needs_setup = False

        def snapshot(self):
            return {"state": "online", "detail": "", "interval": 3, "reject_remaining": 0}

        def fetch_flux(self):
            return {"已用流量": "3.4 GB"}

        def force_reconnect(self): ...
        def on_change(self, cb): ...
        def save_credentials(self, *a): ...
        def test_credentials(self, *a):
            return True, "ok"

    desk = Desk()
    desk.start()
    win = None
    try:
        win = Shell(FakeKernel(), desk=desk)
        win._on_flux()
        ok = _wait_for(lambda: desk.flux_window is not None
                       and desk.flux_window.has_result())
        assert ok, "面板查流量应通过 Desk 弹出窗口"
        assert "3.4 GB" in desk.flux_window.content(), desk.flux_window.content()
    finally:
        if win is not None:
            try:
                win.destroy()
            except Exception:  # noqa: BLE001
                pass
        desk.stop()


check("托盘动作走注入回调", t11_tray_flux_and_log_use_injected_callbacks)
check("托盘不自行查流量", t11_tray_flux_does_not_fetch_itself)
check("面板与托盘共用 Desk", t11_panel_flux_button_uses_same_desk)

print("== 循环12：门户自动探测（少填：302 劫持页自报门户地址）==")


def t12_parse_location_basic():
    """302 Location → 门户基址（scheme+host），路径查询丢弃。"""
    from keeper import parse_portal_location as P
    assert P({"Location": "http://1.1.1.2/ac_portal/pc.html?ret=x"}) == "http://1.1.1.2"
    assert P({"Location": "https://a.stu.edu.cn/portal/"}) == "https://a.stu.edu.cn"
    assert P({"location": "http://1.1.1.2/"}) == "http://1.1.1.2", "header 大小写不敏感"


def t12_parse_location_security_rejects():
    """安全边界：非 http/https、环回、localhost、链路本地一律拒绝（防钓鱼重定向）。

    注：校园门户本就住在私有段（1.1.1.2/10.x/172.16-31/28.x）——这些是产品
    核心目标，不拒绝；但凭据绝不自动发送，探测阶段只做无凭据 GET 指纹验证。
    """
    from keeper import parse_portal_location as P
    assert P({"Location": "ftp://1.1.1.2/"}) == ""
    assert P({"Location": "javascript:alert(1)"}) == ""
    assert P({"Location": "http://127.0.0.1:8080/"}) == ""
    assert P({"Location": "http://localhost/"}) == ""
    assert P({"Location": "http://169.254.1.1/"}) == ""
    assert P({"Location": "/relative/path"}) == "", "相对 Location 不可信"
    assert P({}) == ""


check("Location 解析出门户基址", t12_parse_location_basic)
check("Location 安全拒绝（scheme/环回/localhost/link-local）", t12_parse_location_security_rejects)


def t12_detect_portal_happy():
    """探测点被 302 劫持 + 登录页含 ac_portal 指纹 → 返回门户基址。"""
    from keeper import detect_portal

    calls = []

    def fake_http(host, ip, path, **kw):
        calls.append((host, path))
        if "generate_204" in path:
            return 302, {"Location": "http://1.1.1.2/ac_portal/pc.html"}, ""
        return 200, {}, "<html>opr=pwdLogin ac_portal</html>"

    got = detect_portal(_http=fake_http)
    assert got == "http://1.1.1.2", got
    assert any("pc.html" in c[1] or "login" in c[1] for c in calls), calls


def t12_detect_portal_rejects_no_credential_leak():
    """三条防线：已登录(204)→空；指纹不符→空；劫持到环回→空。绝不发凭据。"""
    from keeper import detect_portal

    def http_204(host, ip, path, **kw):
        return 204, {}, ""
    assert detect_portal(_http=http_204) == "", "已认证不该给出门户"

    def http_fake_portal(host, ip, path, **kw):
        if "generate_204" in path:
            return 302, {"Location": "http://1.1.1.2/"}, ""
        return 200, {}, "<html>router admin login</html>"  # 无 ac_portal 指纹
    assert detect_portal(_http=http_fake_portal) == "", "指纹不符不得采信"

    def http_loopback(host, ip, path, **kw):
        return 302, {"Location": "http://127.0.0.1:9/"}, ""
    assert detect_portal(_http=http_loopback) == "", "环回劫持拒绝"


check("detect_portal 劫持指纹链", t12_detect_portal_happy)
check("detect_portal 三防线不泄凭据", t12_detect_portal_rejects_no_credential_leak)


def t12_lan_probe_derived_from_dns():
    """通用化：内网探测地址从 campus_dns 网段推导，不再写死汕大 172.29。"""
    from keeper import lan_probe_address as L
    assert L("10.129.17.10") == "10.129.255.254"      # 汕大
    assert L("192.168.1.1") == "192.168.255.254"      # 任意 192.168 学校
    assert L("172.20.3.4") == "172.20.255.254"        # 其他 172 段学校
    assert L("") == "172.29.255.254"                  # 未配置 → 兼容旧默认
    assert L("not-an-ip") == "172.29.255.254"
    assert L("2001:db8::1") == "172.29.255.254"       # IPv6 不支持 → 回退


check("内网探测地址按 DNS 网段推导", t12_lan_probe_derived_from_dns)

print("== 循环13：向导自动探测（少填：服务器不用手打）==")


def t13_wizard_auto_detect():
    """向导打开即自动探测门户并填入服务器字段；表单含"自动检测"重试按钮。"""
    import time
    from shell.app import Shell

    class K:
        needs_setup = True

        def snapshot(self):
            return {"state": "starting", "detail": "", "interval": 3, "reject_remaining": 0}

        def fetch_flux(self):
            return {}

        def force_reconnect(self): ...
        def on_change(self, cb): ...
        def save_credentials(self, *a): ...
        def test_credentials(self, *a):
            return True, "ok"

        def detect_portal(self):
            return "http://1.1.1.2"

    win = Shell(K())
    try:
        deadline = time.time() + 10
        got = ""
        while time.time() < deadline:
            win.update()
            got = win.e_server.get()
            if got == "http://1.1.1.2":
                break
            time.sleep(0.05)
        assert got == "http://1.1.1.2", f"服务器应自动填入探测到的门户，实际 {got!r}"
        # 重试按钮存在
        found = []

        def walk(w):
            for c in w.winfo_children():
                if isinstance(c, __import__("tkinter").Button) and \
                        "自动检测" in c.cget("text"):
                    found.append(c)
                walk(c)
        walk(win)
        assert found, "向导应有'自动检测'按钮供手动重试"
    finally:
        win.destroy()


check("向导自动探测填服务器+重试按钮", t13_wizard_auto_detect)


def t13_panel_log_button_posts_path():
    """面板"打开日志"必须真的把日志路径 post 给 Desk（P0-2 回归：曾因把
    Path 常量当函数调，点击即 TypeError，且 pythonw 下完全静默）。"""
    from shell.app import Shell
    from shell.desk import Desk

    class K:
        needs_setup = False

        def snapshot(self):
            return {"state": "online", "detail": "", "interval": 3, "reject_remaining": 0}

        def fetch_flux(self):
            return {}

        def force_reconnect(self): ...
        def on_change(self, cb): ...
        def save_credentials(self, *a): ...
        def test_credentials(self, *a):
            return True, "ok"

        def detect_portal(self):
            return ""

    desk = Desk()
    desk.start()
    win = None
    try:
        win = Shell(K(), desk=desk)
        win._on_log()  # 不得抛 TypeError
        ok = _wait_for(lambda: desk.log_window is not None, timeout=20.0)
        assert ok, "面板打开日志应在 Desk 弹出日志窗"
    finally:
        if win is not None:
            try:
                win.destroy()
            except Exception:  # noqa: BLE001
                pass
        desk.stop()


check("面板打开日志按钮真实可用", t13_panel_log_button_posts_path)

print(f"\n结果: PASS={len(PASS)} FAIL={len(FAIL)}")
sys.exit(1 if FAIL else 0)
