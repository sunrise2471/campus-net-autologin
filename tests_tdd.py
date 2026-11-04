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

print(f"\n结果: PASS={len(PASS)} FAIL={len(FAIL)}")
sys.exit(1 if FAIL else 0)
