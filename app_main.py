# -*- coding: utf-8 -*-
"""campus-net-autologin 唯一启动入口：keeper + 托盘 + 面板同进程。

python app_main.py        终端运行（日志可见）
pythonw app_main.py       静默常驻（自启用）
"""
from __future__ import annotations

import logging
import sys
import threading
from pathlib import Path

ROOT = Path(__file__).resolve().parent
sys.path.insert(0, str(ROOT))
sys.path.insert(0, str(ROOT / "shell"))

from keeper import Keeper, load_config, ensure_config, setup_logging  # noqa: E402


def assemble(start_keeper: bool = True):
    """装配单进程应用：返回 (keeper, tray, panel_factory)。

    - keeper: 状态机线程（可选启动）
    - tray:   pystray 托盘（缺依赖返回 None，纯后台降级）
    - panel_factory: 惰性创建 tkinter 面板窗口的工厂（托盘菜单调用）
    """
    from credentials import migrate_ini_placeholder

    log = logging.getLogger("keeper")
    cfg = load_config()
    cfg = ensure_config(cfg)          # 首跑引导生成（可能写入明文）
    if not cfg:
        return None, None, None
    cfg = migrate_ini_placeholder(cfg)  # 迁移到 keyring（在生成之后，防首跑明文残留）

    keeper = Keeper(cfg)
    if start_keeper:
        threading.Thread(target=keeper.run, daemon=True).start()

    # 托盘（keeper.py 的 Tray 类：状态色 + 六项菜单，含"打开面板"）
    tray = None
    try:
        from keeper import Tray
        tray = Tray(keeper, on_open_panel=panel_factory)
    except Exception as exc:  # noqa: BLE001 缺 pystray/Pillow 时降级
        log.info("托盘不可用（%s），纯后台模式", exc)

    # 面板工厂：点托盘"打开面板"才建 tkinter 窗口（主线程由 tray.run 占据，
    # tkinter 必须在自己的主线程——用独立线程跑 tk mainloop）
    def panel_factory():
        def _run():
            try:
                from shell.app import Shell
                Shell(keeper).mainloop()
            except Exception as exc:  # noqa: BLE001
                log.warning("面板异常退出: %s", exc)
        threading.Thread(target=_run, daemon=True).start()

    return keeper, tray, panel_factory


def main() -> None:
    setup_logging()
    log = logging.getLogger("keeper")
    from keeper import acquire_single_instance
    if not acquire_single_instance():
        log.error("已有实例在运行（keeper.lock 被占用），退出")
        return
    keeper, tray, panel_factory = assemble()
    if keeper is None:
        return
    if tray is not None:
        tray.icon.run(setup=lambda ic: setattr(ic, "visible", True))
        # 托盘退出后同步停 keeper
        keeper.stop_evt.set()
        keeper.force_evt.set()
    else:
        keeper.run()  # 纯后台阻塞


if __name__ == "__main__":
    main()
