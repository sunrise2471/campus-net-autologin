# -*- coding: utf-8 -*-
"""campus-net-autologin 唯一启动入口：keeper + 托盘 + 面板同进程。

python app_main.py        终端运行（日志可见）
pythonw app_main.py       静默常驻（自启用）
"""
from __future__ import annotations

import logging
import sys
import threading
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parent
sys.path.insert(0, str(ROOT))
sys.path.insert(0, str(ROOT / "shell"))

from keeper import Keeper, load_config, ensure_config, setup_logging  # noqa: E402


class KeeperFacade:
    """把运行中的 Keeper 适配为 shell.Kernel 协议（面板只认这个接口）。

    面板编辑凭据时热更新 keeper 内存态，无需重启进程。
    """

    def __init__(self, keeper: Keeper) -> None:
        self.k = keeper
        self.needs_setup = False

    def snapshot(self) -> dict:
        k = self.k
        remain = max(0, int(k.reject_until - time.monotonic()))
        state = k.state if k.state in ("online", "portal_down", "rejected") else "offline"
        return {"state": state, "detail": k.state_detail,
                "interval": k.interval, "reject_remaining": remain}

    def force_reconnect(self) -> None:
        self.k.force_evt.set()

    def fetch_flux(self) -> dict:
        return self.k.fetch_flux()

    def on_change(self, callback) -> None:
        self.k.on_state = callback

    def test_credentials(self, username: str, password: str, server: str) -> tuple[bool, str]:
        k = self.k
        old = dict(k.cfg)
        try:
            k.cfg["username"] = username
            k.cfg["password"] = password
            k.cfg["server"] = server
            k.form = {**k.form, "userName": username, "pwd": password}
            return k.do_login()
        finally:
            k.cfg.update(old)

    def save_credentials(self, username: str, password: str, server: str) -> None:
        from credentials import save_password
        import configparser
        import io
        import keeper as _keeper
        save_password(username, password)
        k = self.k
        k.cfg.update({"username": username, "server": server, "password": "<keyring>"})
        k.form = {**k.form, "userName": username, "pwd": password}
        parser = configparser.ConfigParser(interpolation=None)
        parser["keeper"] = {kk: str(vv) for kk, vv in k.cfg.items()}
        buf = io.StringIO()
        parser.write(buf)
        _keeper.CONFIG_FILE.write_text(buf.getvalue(), encoding="utf-8")


class SetupFacade:
    """无配置时的向导内核替身：test/save 不依赖运行中的 keeper。

    frozen exe 双击首跑（无控制台）走 GUI 向导，而非 console input() 崩溃。
    """

    needs_setup = True

    def snapshot(self) -> dict:
        return {"state": "starting", "detail": "首次配置中", "interval": 3,
                "reject_remaining": 0}

    def force_reconnect(self) -> None:
        pass

    def fetch_flux(self) -> dict:
        return {"提示": "配置完成后可查流量"}

    def on_change(self, callback) -> None:
        pass

    def test_credentials(self, username: str, password: str, server: str) -> tuple[bool, str]:
        import keeper as _keeper
        cfg = dict(_keeper.DEFAULTS)
        cfg.update({"username": username, "password": password, "server": server})
        try:
            return _keeper.Keeper(cfg).do_login()
        except Exception as exc:  # noqa: BLE001
            return False, f"测试异常: {exc}"

    def save_credentials(self, username: str, password: str, server: str) -> None:
        import configparser
        import io
        import keeper as _keeper
        from credentials import save_password
        save_password(username, password)
        cfg = dict(_keeper.DEFAULTS)
        cfg.update({"username": username, "server": server, "password": "<keyring>"})
        parser = configparser.ConfigParser(interpolation=None)
        parser["keeper"] = {k: str(v) for k, v in cfg.items()}
        buf = io.StringIO()
        parser.write(buf)
        _keeper.CONFIG_FILE.write_text(buf.getvalue(), encoding="utf-8")


def assemble(cfg):
    """装配单进程应用：返回 (keeper, tray, facade)。keeper 未启动，由 main 决定。"""
    keeper = Keeper(cfg)
    facade = KeeperFacade(keeper)

    # 面板工厂：点托盘"打开面板"才建 tkinter 窗口（tk 须在自己线程跑 mainloop）
    def panel_factory():
        def _run():
            try:
                from shell.app import Shell
                Shell(facade).mainloop()
            except Exception as exc:  # noqa: BLE001
                logging.getLogger("keeper").warning("面板异常退出: %s", exc)
        threading.Thread(target=_run, daemon=True).start()

    # 托盘（keeper.py 的 Tray：状态色 + 七项菜单，含"打开面板"）
    tray = None
    try:
        from keeper import Tray
        tray = Tray(keeper, on_open_panel=panel_factory)
    except Exception as exc:  # noqa: BLE001 缺 pystray/Pillow 时降级
        logging.getLogger("keeper").info("托盘不可用（%s），纯后台模式", exc)

    return keeper, tray, facade


def main() -> None:
    setup_logging()
    log = logging.getLogger("keeper")
    from keeper import acquire_single_instance, load_config, ensure_config
    if not acquire_single_instance():
        log.error("已有实例在运行（keeper.lock 被占用），退出")
        return
    cfg = load_config()
    if not (cfg.get("username") and cfg.get("password")):
        # 首跑：有控制台用 console 向导；frozen/无控制台用 GUI 向导
        if sys.stdin and sys.stdin.isatty():
            cfg = ensure_config(cfg)
            if not cfg:
                return
        else:
            from credentials import migrate_ini_placeholder  # noqa: F401
            from shell.app import Shell
            log.info("首次运行且无控制台，打开 GUI 配置向导")
            Shell(SetupFacade()).mainloop()
            return
    from credentials import migrate_ini_placeholder
    cfg = migrate_ini_placeholder(cfg)
    keeper, tray, _facade = assemble(cfg)
    if tray is not None:
        threading.Thread(target=keeper.run, daemon=True).start()
        try:
            tray.icon.run(setup=lambda ic: setattr(ic, "visible", True))
        except Exception as exc:  # noqa: BLE001 无桌面会话（RDP/服务）时降级
            log.warning("托盘运行失败（%s），转纯后台模式", exc)
            keeper.run()
            return
        keeper.stop_evt.set()
        keeper.force_evt.set()
    else:
        keeper.run()  # 纯后台阻塞


if __name__ == "__main__":
    main()
