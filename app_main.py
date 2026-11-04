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
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

from keeper import (Keeper, load_config, ensure_config, setup_logging,  # noqa: E402
                    acquire_single_instance, save_config, LOG_FILE, CONFIG_FILE)


def _store_password(user: str, pwd: str) -> str:
    """密码进 keyring；不可用则明文降级并**日志告警**（README 承诺，P1-4：
    旧实现静默 pass，明文躺 ini 无人知晓）。返回应写入 ini 的值。"""
    from shell.credentials import save_password, PLACEHOLDER
    log = logging.getLogger("keeper")
    try:
        save_password(user, pwd)
        return PLACEHOLDER
    except Exception as exc:  # noqa: BLE001 keyring 后端异常（域机/精简系统）
        log.warning("keyring 不可用（%s），密码以明文暂存 %s ——修复凭据管理器后"
                    "重新保存即可", exc, CONFIG_FILE)
        return pwd


class KeeperFacade:
    """把运行中的 Keeper 适配为 shell.Kernel 协议（面板只认这个接口）。"""

    def __init__(self, keeper: Keeper) -> None:
        self.k = keeper
        self.needs_setup = False

    def snapshot(self) -> dict:
        k = self.k
        remain = max(0, int(k.reject_until - time.monotonic()))
        state = k.state if k.state in ("online", "portal_down", "rejected") else (
            "starting" if k.state == "starting" else "offline")
        return {"state": state, "detail": k.state_detail,
                "interval": k.interval, "reject_remaining": remain}

    def force_reconnect(self) -> None:
        self.k.request_reconnect()

    def fetch_flux(self) -> dict:
        return self.k.fetch_flux()

    def on_change(self, callback) -> None:
        self.k.add_state_listener(callback)

    def test_credentials(self, username: str, password: str, server: str) -> tuple[bool, str]:
        # 一次性探针，绝不改运行中 keeper 的 cfg/form（审查 P0-3）；
        # 传入临时 cfg 副本（仅替换待测 server/账号），与主链路同构
        cfg = {**self.k.cfg, "server": server, "username": username}
        return Keeper.probe_login(cfg, username, password)

    def detect_portal(self) -> str:
        from keeper import detect_portal
        return detect_portal(probe_ips=str(self.k.cfg.get("probe_ips", "")),
                             bind_ip=self.k.bind_ip,
                             campus_dns=str(self.k.cfg.get("campus_dns", "")),
                             login_page=str(self.k.cfg.get("login_page", "")))

    def save_credentials(self, username: str, password: str, server: str) -> None:
        stored = _store_password(username, password)
        k = self.k
        k.cfg.update({"username": username, "server": server, "password": stored})
        k.form = {**k.form, "userName": username, "pwd": password}
        save_config(k.cfg)  # 增量写，保留 [form]（审查 P1-10）
        k.request_reconnect()  # 改完立即用新凭据重连（审查 P1-14）

    def get_settings(self) -> dict:
        return dict(self.k.cfg)

    def save_settings(self, values: dict) -> None:
        """设置页保存：合并 cfg → ini 持久化 → 热重载（保存即生效）。"""
        k = self.k
        k.cfg.update({kk: str(vv) for kk, vv in values.items()})
        save_config(k.cfg)
        k.apply_config(dict(k.cfg))


class SetupFacade:
    """无配置时的向导内核替身：test/save 不依赖运行中的 keeper。"""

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
        cfg = load_config()
        cfg["server"] = server
        return Keeper.probe_login(cfg, username, password)

    def detect_portal(self) -> str:
        from keeper import detect_portal
        cfg = load_config()
        return detect_portal(probe_ips=str(cfg.get("probe_ips", "")),
                             campus_dns=str(cfg.get("campus_dns", "")),
                             login_page=str(cfg.get("login_page", "")))

    def save_credentials(self, username: str, password: str, server: str) -> None:
        stored = _store_password(username, password)
        cfg = load_config()  # 增量：基于现有配置改，不重建（审查 P1-11）
        cfg.update({"username": username, "server": server, "password": stored})
        save_config(cfg)

    def get_settings(self) -> dict:
        return load_config()

    def save_settings(self, values: dict) -> None:
        cfg = load_config()
        cfg.update({kk: str(vv) for kk, vv in values.items()})
        save_config(cfg)


def assemble(cfg):
    """装配单进程应用：返回 (keeper, tray, facade)。keeper 未启动，由 main 决定。"""
    keeper = Keeper(cfg)
    facade = KeeperFacade(keeper)
    panel_ref = {"win": None}
    panel_lock = threading.Lock()  # 连点"打开面板"防双窗（P2-22）

    # 辅助窗口宿主：托盘"查流量/查看日志"与面板按钮共用同一实现
    # （2026-11-04 用户反馈：托盘气泡常被 Win11 吞掉、记事本看日志体验差）
    from shell.desk import Desk
    desk = Desk()
    desk.start()

    def panel_factory():
        # 单例面板：已开则置顶，不重复开窗（审查 P2-23；P2-22 补锁防连点双窗）
        with panel_lock:
            cur = panel_ref["win"]
            if cur is not None:
                if cur != "pending":
                    try:
                        cur.lift(); cur.focus_force()
                    except Exception:  # noqa: BLE001
                        pass
                return
            panel_ref["win"] = "pending"

        def _run():
            win = None
            try:
                from shell.app import Shell
                win = Shell(facade, desk=desk)
                panel_ref["win"] = win
                win.mainloop()
            except Exception as exc:  # noqa: BLE001
                logging.getLogger("keeper").warning("面板异常退出: %s", exc)
            finally:
                panel_ref["win"] = None
        threading.Thread(target=_run, daemon=True).start()

    tray = None
    try:
        from keeper import Tray
        tray = Tray(keeper, on_open_panel=panel_factory,
                    on_flux=lambda: desk.post("flux", kernel=keeper),
                    on_log=lambda: desk.post("log", path=LOG_FILE))
    except Exception as exc:  # noqa: BLE001 缺 pystray/Pillow 时降级
        logging.getLogger("keeper").info("托盘不可用（%s），纯后台模式", exc)

    return keeper, tray, facade


def _effective_config():
    """解析配置并还原 keyring 密码；明文遗留则迁移；凭据缺失返回 (cfg, False)。"""
    from shell.credentials import load_password, save_password, PLACEHOLDER
    cfg = load_config()
    user = cfg.get("username", "")
    pwd = cfg.get("password", "")
    if pwd == PLACEHOLDER:
        cfg["password"] = load_password(user)  # 凭据丢失则空 → 触发向导（审查 P1-9）
    elif pwd and user:
        # 明文遗留（旧版/控制台首跑）→ 迁移进 keyring，ini 改占位
        try:
            save_password(user, pwd)
            cfg["password"] = PLACEHOLDER
            save_config(cfg)
        except Exception as exc:  # noqa: BLE001 keyring 不可用则保留明文，仍可用
            logging.getLogger("keeper").warning(
                "keyring 不可用（%s），密码暂以明文存于 %s ——修复后重新保存凭据即可",
                exc, CONFIG_FILE)
    return cfg, bool(user and cfg.get("password"))


def main() -> None:
    setup_logging()
    log = logging.getLogger("keeper")
    if not acquire_single_instance():
        log.error("已有实例在运行（keeper.lock 被占用），退出")
        return
    # 首跑循环：向导（console 或 GUI）保存后回到这里，凭据齐了就启动守护
    for _ in range(3):
        cfg, ready = _effective_config()
        if ready:
            break
        if sys.stdin and sys.stdin.isatty():
            cfg = ensure_config(cfg)
            if not cfg:
                return
            continue
        # 无控制台（frozen 双击）：GUI 向导，保存后 loop 重启
        from shell.app import Shell
        log.info("首次运行且无控制台，打开 GUI 配置向导")
        Shell(SetupFacade()).mainloop()
        cfg2, ready2 = _effective_config()
        if ready2:
            continue  # 用户已保存 → 下轮启动守护
        log.info("向导关闭且未配置，退出")
        return
    else:
        return

    keeper, tray, _facade = assemble(cfg)
    if tray is None:
        keeper.run()  # 纯后台阻塞
        return
    # 单一启动点：先起 keeper 线程，icon.run 抛错则停线程再降级（审查 P1-15）
    kt = threading.Thread(target=keeper.run, daemon=True)
    kt.start()
    try:
        tray.icon.run(setup=lambda ic: setattr(ic, "visible", True))
    except Exception as exc:  # noqa: BLE001 无桌面会话（RDP/服务）
        log.warning("托盘运行失败（%s），转纯后台模式", exc)
        keeper.stop_evt.set(); keeper.force_evt.set(); kt.join(timeout=5)
        keeper.run()
        return
    keeper.stop_evt.set(); keeper.force_evt.set(); kt.join(timeout=5)


if __name__ == "__main__":
    main()
