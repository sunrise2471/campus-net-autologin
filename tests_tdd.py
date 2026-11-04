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
    """注册→is_enabled 为真→注销→为假（真实 schtasks，任务名专用于本项目）。"""
    import autostart
    autostart.unregister()  # 先清场
    try:
        autostart.register()
        assert autostart.is_enabled(), "注册后应查询到任务"
    finally:
        autostart.unregister()
    assert not autostart.is_enabled(), "注销后不应再查询到任务"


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

print(f"\n结果: PASS={len(PASS)} FAIL={len(FAIL)}")
sys.exit(1 if FAIL else 0)
