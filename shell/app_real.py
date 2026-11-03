# -*- coding: utf-8 -*-
"""RealKernel：把 keeper.py 内核适配为 shell/kernel_api.Kernel 契约。

接入原则：外壳不直接 import keeper 的类去 new——keeper 进程是独立常驻的，
外壳通过其状态快照与事件与之协作（进程内适配模式，适用于 keeper 被作为
库内嵌启动的场景；跨进程模式留待需要时加 socket/命名管道）。

本模块提供两种装配：
- EmbeddedKernel：在外壳进程内直接跑 keeper 线程（开发/单机场景，v1.0 默认）
- 状态来源：keeper.Keeper 实例（tick 状态机），不重复实现判定逻辑
"""
from __future__ import annotations

import sys
import threading
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))
sys.path.insert(0, str(Path(__file__).resolve().parent))

from kernel_api import STATE_LABELS  # noqa: E402


class EmbeddedKernel:
    """在外壳进程内装配真内核。keeper 的 state/state_detail 直接复用。"""

    def __init__(self, start_keeper: bool = True) -> None:
        import logging

        import keeper as keeper_mod
        from credentials import load_password, save_password, migrate_ini_placeholder

        self._keeper_mod = keeper_mod
        keeper_mod.setup_logging()
        self.log = logging.getLogger("keeper")

        cfg = keeper_mod.load_config()
        cfg = migrate_ini_placeholder(cfg)  # 旧明文 ini 自动迁 keyring
        self._cfg = cfg
        self._observer = False
        if not (cfg.get("username") and cfg.get("password")):
            self._needs_setup = True
            self.k = None
        else:
            self._needs_setup = False
            self.k = None
            if start_keeper:
                # 单实例锁：托盘 keeper 在岗时外壳进观察模式，防同账号互踢风暴
                if keeper_mod.acquire_single_instance():
                    self.k = keeper_mod.Keeper(cfg)
                    threading.Thread(target=self.k.run, daemon=True).start()
                else:
                    self._observer = True
                    self.log.warning("已有 keeper 实例在运行（锁被占），外壳进入观察模式")

    # ---------------- Kernel 契约 ----------------

    @property
    def needs_setup(self) -> bool:
        return self._needs_setup

    def snapshot(self) -> dict:
        if self.k is None:
            detail = ("尚未配置账号" if self._needs_setup
                      else "已有 keeper 实例在运行（观察模式）")
            return {"state": "starting", "detail": detail,
                    "interval": 3, "reject_remaining": 0}
        k = self.k
        remain = max(0, int(k.reject_until - __import__("time").monotonic()))
        state = k.state if k.state in STATE_LABELS else "offline"
        return {"state": state, "detail": k.state_detail,
                "interval": k.interval, "reject_remaining": remain}

    def force_reconnect(self) -> None:
        if self.k is not None:
            self.k.force_evt.set()

    def fetch_flux(self) -> dict:
        if self.k is None:
            return {"错误": "尚未配置账号"}
        return self.k.fetch_flux()

    def on_change(self, callback) -> None:
        if self.k is not None:
            self.k.on_state = callback

    def save_credentials(self, username: str, password: str, server: str) -> None:
        from credentials import save_password
        save_password(username, password)
        self._cfg.update({"username": username, "server": server,
                          "password": "<keyring>"})
        # ini 写占位；密码只进凭据管理器
        import configparser
        parser = configparser.ConfigParser(interpolation=None)
        parser["keeper"] = {k: str(v) for k, v in self._cfg.items()}
        self._keeper_mod.CONFIG_FILE  # noqa: B018 确保模块绑定存在
        from keeper_paths import write_ini
        write_ini(parser)
        self.log.info("配置已保存（密码入凭据管理器）")

    def apply_credentials(self) -> tuple[bool, str]:
        """向导"保存并立即测试"成功后启动守护（单实例锁防双开）。"""
        if self.k is not None:
            return True, "守护已在运行"
        from credentials import load_password
        pwd = load_password(self._cfg.get("username", ""))
        if not pwd:
            return False, "凭据管理器中未找到密码，请重新保存"
        self._cfg["password"] = pwd
        if not self._keeper_mod.acquire_single_instance():
            return False, "已有 keeper 实例在运行（托盘），请先退出托盘程序"
        self.k = self._keeper_mod.Keeper(self._cfg)
        self._needs_setup = False
        threading.Thread(target=self.k.run, daemon=True).start()
        return True, "守护已启动"

    def test_credentials(self, username: str, password: str, server: str) -> tuple[bool, str]:
        """用给定凭据对目标服务器试登录一次（不改当前内核状态）。"""
        import requests
        import urllib3
        urllib3.disable_warnings(urllib3.exceptions.InsecureRequestWarning)
        s = requests.Session()
        s.trust_env = False
        s.verify = str(self._cfg.get("ssl_verify", "false")).lower() == "true"
        form = {"opr": "pwdLogin", "rememberPwd": "1",
                "userName": username, "pwd": password}
        headers = {"User-Agent": self._cfg.get("user_agent", "campus-net-autologin/1.0"),
                   "Referer": server + self._cfg.get("login_page", "/ac_portal/default/pc.html")}
        try:
            r = s.post(server + "/ac_portal/login.php", data=form,
                       headers=headers, timeout=6)
        except requests.RequestException as exc:
            return False, f"服务器无响应：{exc.__class__.__name__}"
        r.encoding = "utf-8"
        return self._keeper_mod.Keeper.parse_login(r.text)


def main() -> None:
    """外壳带真内核启动入口：python shell/app_real.py"""
    from app import Shell
    Shell(EmbeddedKernel()).mainloop()


if __name__ == "__main__":
    main()
