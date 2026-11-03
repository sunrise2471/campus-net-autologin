#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""campus-net-autologin — ac_portal 系校园网自动掉线检测与自动重连守护。

适用：登录接口为 {server}/ac_portal/login.php、表单 opr=pwdLogin 的校园网
（华为系 ac_portal 门户；默认配置为汕头大学 a.stu.edu.cn）。

掉线检测（三层防误判）：公网 204 探测 → 认证服务器存活确认 → 登录响应二次校验。
被拒（额度用尽/密码错）→ 记录原因并单独长退避，不空转。
掉线恢复时间 <= interval + probe_timeout 秒。

代理/加速器共存：trust_env=False；默认不绑定网卡（实测 TUN 下绑定反而不通），
可选 bind_ip 逃生口；恢复成功后可选 mihomo API 联动（flush fake-ip、清死连接）。
"""

from __future__ import annotations

import configparser
import getpass
import io
import json
import logging
from logging.handlers import RotatingFileHandler
import os
import re
import sys
import threading
import time
import webbrowser
from pathlib import Path

import requests
import urllib3

# 校园网门户多为自签证书；config.ini 里 ssl_verify=true 可打开校验
urllib3.disable_warnings(urllib3.exceptions.InsecureRequestWarning)

# ---------------- 常量与配置 ----------------

BASE_DIR = Path(__file__).resolve().parent
CONFIG_FILE: Path = BASE_DIR / "config.ini"
LOG_FILE: Path = BASE_DIR / "keeper.log"

DEFAULTS = {
    "server": "https://a.stu.edu.cn",
    "username": "",
    "password": "",
    "probe_url": "http://connect.rom.miui.com/generate_204",
    "probe_timeout": "3",
    "interval": "3",
    "reject_backoff": "600",
    "portal_down_wait": "30",
    "ssl_verify": "false",
    "bind_ip": "",
    "clash_api_url": "",
    "clash_api_secret": "",
    "login_page": "/ac_portal/default/pc.html?tabs=pwd",
    "user_agent": ("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 "
                   "(KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"),
}

FORM_BASE = {"opr": "pwdLogin", "rememberPwd": "1"}


def clamp(value: float, low: float, high: float, name: str) -> float:
    """配置数值钳制：越界取边界并告警，避免填错导致脚本异常。"""
    if low <= value <= high:
        return value
    logging.getLogger("keeper").warning("配置 %s=%s 超出 [%s, %s]，已钳制", name, value, low, high)
    return max(low, min(high, value))


def _read_ini() -> configparser.ConfigParser:
    """集中读取 config.ini（与脚本同目录的固定常量路径，无用户输入参与）。"""
    parser = configparser.ConfigParser()
    if CONFIG_FILE.is_file():
        parser.read(CONFIG_FILE, encoding="utf-8")
    return parser


def setup_logging() -> None:
    log = logging.getLogger("keeper")
    log.setLevel(logging.INFO)
    fmt = logging.Formatter("%(asctime)s %(levelname)s %(message)s", "%Y-%m-%d %H:%M:%S")
    file_h = RotatingFileHandler(LOG_FILE, maxBytes=1_000_000, backupCount=3, encoding="utf-8")
    file_h.setFormatter(fmt)
    log.addHandler(file_h)
    if sys.stdout and sys.stdout.isatty():
        try:
            sys.stdout.reconfigure(encoding="utf-8", errors="replace")
        except Exception:  # noqa: BLE001 老终端不支持 reconfigure
            pass
        con = logging.StreamHandler()
        con.setFormatter(fmt)
        log.addHandler(con)


def load_config() -> dict:
    cfg = dict(DEFAULTS)
    parser = _read_ini()
    if parser.has_section("keeper"):
        cfg.update({k: v for k, v in parser.items("keeper")})
    return cfg


def load_form_extras() -> dict:
    """[form] 节：各校 ac_portal 表单差异字段（可选），覆盖/扩展默认表单。"""
    parser = _read_ini()
    return dict(parser["form"]) if parser.has_section("form") else {}


def save_config(cfg: dict) -> None:
    parser = configparser.ConfigParser()
    parser["keeper"] = {k: str(v) for k, v in cfg.items()}
    buf = io.StringIO()
    parser.write(buf)
    CONFIG_FILE.write_text(buf.getvalue(), encoding="utf-8")
    logging.getLogger("keeper").info("已写入配置 %s", CONFIG_FILE)


def ensure_config(cfg: dict) -> dict | None:
    """无配置文件时交互式引导生成；pythonw 无 stdin 时报错并指引先手动跑一次。"""
    if cfg["username"] and cfg["password"]:
        return cfg
    if CONFIG_FILE.exists():
        logging.getLogger("keeper").error("config.ini 缺少 username/password，请编辑后重启")
        return None
    if not (sys.stdin and sys.stdin.isatty()):
        logging.getLogger("keeper").error(
            "未找到 config.ini：请在终端手动运行一次 python keeper.py 完成账号初始化")
        return None
    print("首次运行，请填写校园网账号（明文保存在 config.ini，请勿提交仓库或外传）")
    cfg["username"] = input("账号: ").strip()
    cfg["password"] = getpass.getpass("密码: ").strip()
    if not cfg["username"]:
        return None
    save_config(cfg)
    return cfg

# ---------------- 核心逻辑 ----------------

class Keeper:
    """三层探测 + 自动登录 + 恢复联动的常驻守护。"""

    def __init__(self, cfg: dict) -> None:
        self.cfg = cfg
        self.log = logging.getLogger("keeper")
        self.session = self._build_session()
        self.form = {**FORM_BASE, "userName": cfg["username"], "pwd": cfg["password"],
                     **load_form_extras()}
        self.interval = clamp(float(cfg["interval"]), 1, 300, "interval")
        self.probe_timeout = clamp(float(cfg["probe_timeout"]), 1, 15, "probe_timeout")
        self.reject_backoff = clamp(float(cfg["reject_backoff"]), 60, 86400, "reject_backoff")
        self.portal_down_wait = clamp(float(cfg["portal_down_wait"]), 5, 600, "portal_down_wait")
        self.reject_until = 0.0
        self.extra_wait = 0.0
        self.state = "starting"
        self.state_detail = ""
        self.force_evt = threading.Event()
        self.stop_evt = threading.Event()
        self.on_state = None  # 托盘注册的状态回调

    def _build_session(self) -> requests.Session:
        s = requests.Session()
        s.trust_env = False
        s.verify = str(self.cfg["ssl_verify"]).lower() == "true"
        bind = str(self.cfg.get("bind_ip", "")).strip()
        if bind:
            adapter = requests.adapters.HTTPAdapter(source_address=(bind, 0))
            s.mount("http://", adapter)
            s.mount("https://", adapter)
            self.log.info("已绑定网卡 IP %s", bind)
        return s

    def _headers(self) -> dict:
        return {"User-Agent": self.cfg["user_agent"],
                "Referer": self.cfg["server"] + self.cfg["login_page"]}

    def probe_online(self) -> bool:
        """第一层：公网 204 探测。204=在线；302/超时/异常=疑似掉线。"""
        try:
            r = self.session.get(self.cfg["probe_url"], timeout=self.probe_timeout,
                                 allow_redirects=False)
            if r.status_code == 204:
                return True
            if r.status_code == 200 and not r.headers.get("Location"):
                return True
            return False
        except requests.RequestException:
            return False

    def portal_alive(self) -> bool:
        """第二层：认证服务器是否存活（登录页可达即算）。"""
        try:
            r = self.session.get(self.cfg["server"] + self.cfg["login_page"],
                                 timeout=self.probe_timeout)
            return r.status_code < 500
        except requests.RequestException:
            return False

    def do_login(self) -> tuple[bool, str]:
        """第三层：POST 登录并校验响应，返回 (成功, 失败原因)。"""
        try:
            r = self.session.post(self.cfg["server"] + "/ac_portal/login.php",
                                  data=self.form, headers=self._headers(),
                                  timeout=self.probe_timeout)
        except requests.RequestException as exc:
            return False, f"请求异常: {exc}"
        r.encoding = "utf-8"
        return self.parse_login(r.text)

    @staticmethod
    def parse_login(text: str) -> tuple[bool, str]:
        """登录响应校验：兼容 JSON(ret_code) 与文本标记两类门户响应。"""
        t = (text or "").strip()
        low = t.lower()
        if "login_ok" in low or "成功" in t:
            return True, ""
        try:
            data = json.loads(t)
        except ValueError:
            return False, t[:120] or "空响应"
        code = str(data.get("ret_code", data.get("code", "")))
        msg = str(data.get("msg") or data.get("message") or "")[:120]
        if code == "0" or "成功" in msg or "在线" in msg:
            return True, ""
        return False, msg or t[:120] or "未知拒绝"

    def do_logout(self) -> tuple[bool, str]:
        """注销（ac_portal 协议：同端点 opr=logout）。"""
        form = {**self.form, "opr": "logout"}
        try:
            r = self.session.post(self.cfg["server"] + "/ac_portal/login.php",
                                  data=form, headers=self._headers(),
                                  timeout=self.probe_timeout)
        except requests.RequestException as exc:
            return False, f"请求异常: {exc}"
        r.encoding = "utf-8"
        return True, r.text[:120]

    def fetch_flux(self) -> dict:
        """查流量：POST userflux 并解析 HTML 表格（正则替代 bs4，少一个依赖）。"""
        try:
            r = self.session.post(self.cfg["server"] + "/ac_portal/userflux",
                                  headers=self._headers(), timeout=self.probe_timeout)
        except requests.RequestException as exc:
            return {"错误": f"请求异常: {exc}"}
        r.encoding = "utf-8"
        rows = re.findall(
            r"<tr[^>]*>\s*<td[^>]*>(.*?)</td>\s*<td[^>]*>(.*?)</td>\s*</tr>",
            r.text, re.S)
        data = {}
        for raw_k, raw_v in rows:
            k = re.sub(r"<[^>]+>", "", raw_k).replace("：", "").strip()
            v = re.sub(r"<[^>]+>", "", raw_v).strip()
            if k:
                data[k] = v
        return data

    def clash_recover(self) -> None:
        """恢复成功后联动 mihomo API：flush fake-ip 缓存、清理死连接（静默失败）。

        mihomo 是 Clash 系内核（FlClash/Clash Verge/CFW 等）的通用官方接口，
        覆盖 TUN/系统代理两种模式；不开启此功能时代理软件靠自身心跳恢复。
        """
        api = str(self.cfg.get("clash_api_url", "")).strip()
        if not api:
            return
        api = api.rstrip("/")
        headers = {}
        secret = str(self.cfg.get("clash_api_secret", "")).strip()
        if secret:
            headers["Authorization"] = f"Bearer {secret}"
        try:
            self.session.post(api + "/cache/fakeip/flush", timeout=2, headers=headers)
            self.session.delete(api + "/connections", timeout=2, headers=headers)
            self.log.info("已通知 Clash 内核清理 fake-ip 与死连接")
        except requests.RequestException as exc:
            self.log.debug("Clash API 联动失败（不影响联网）: %s", exc)

    def set_state(self, state: str, detail: str = "") -> None:
        """状态变更去重：只有真实变化才记录日志/刷新托盘。"""
        if state != self.state or detail != self.state_detail:
            self.state = state
            self.state_detail = detail
            self.log.info("状态: %s", self.describe_state())
            if self.on_state:
                try:
                    self.on_state()
                except Exception:  # noqa: BLE001 托盘回调异常不中断守护
                    pass

    def describe_state(self) -> str:
        if self.state == "online":
            return "在线"
        if self.state == "rejected":
            return f"登录被拒：{self.state_detail}（退避中）"
        if self.state == "portal_down":
            return f"认证服务器不可达，{int(self.portal_down_wait)}秒后重试"

    def tick(self) -> None:
        """一次探测周期：三层判定 + 按需登录。"""
        if self.probe_online():
            self.set_state("online")
            self.reject_until = 0.0
            self.extra_wait = 0.0
            return
        if not self.portal_alive():
            self.set_state("portal_down")
            self.extra_wait = self.portal_down_wait
            return
        if time.time() < self.reject_until:
            self.set_state("rejected")
            return
        ok, msg = self.do_login()
        if ok:
            self.log.info("自动重连成功")
            self.set_state("online")
            self.reject_until = 0.0
            self.clash_recover()
        else:
            self.log.warning("登录被拒：%s", msg)
            self.reject_until = time.time() + self.reject_backoff
            self.set_state("rejected", msg)

    def run(self) -> None:
        """常驻主循环：interval 秒一探，掉线即时响应，强制重连事件插队。"""
        self.log.info("campus-net-autologin 启动：每 %s 秒探测，掉线自动重连", self.interval)
        self.set_state("online")  # 交给首个 tick 修正
        while not self.stop_evt.is_set():
            self.force_evt.wait(self.interval + self.extra_wait)
            self.force_evt.clear()
            self.extra_wait = 0.0
            if self.stop_evt.is_set():
                break
            try:
                self.tick()
            except Exception as exc:  # noqa: BLE001 单次探测异常不中断守护
                self.log.error("tick 异常（继续守护）: %s", exc)


# ---------------- 托盘 ----------------

TRAY_COLORS = {
    "online": (76, 175, 80),
    "offline": (255, 152, 0),
    "portal_down": (255, 152, 0),
    "rejected": (244, 67, 54),
    "starting": (158, 158, 158),
}


def _make_icon(rgb):
    """运行时绘制状态圆点图标，无需内置图片资源。"""
    try:
        from PIL import Image, ImageDraw
    except ImportError:
        return None
    img = Image.new("RGBA", (64, 64), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    d.ellipse((2, 2, 62, 62), fill=rgb + (255,))
    d.ellipse((14, 14, 50, 50), fill=(255, 255, 255, 255))
    d.ellipse((22, 22, 42, 42), fill=rgb + (255,))
    return img


class Tray:
    """系统托盘：状态颜色 + 五项菜单。pystray/Pillow 缺失时自动降级纯后台。"""

    def __init__(self, keeper: Keeper) -> None:
        import pystray

        self.keeper = keeper
        keeper.on_state = self.refresh
        self.icons = {k: _make_icon(v) for k, v in TRAY_COLORS.items()}
        self.icon = pystray.Icon(
            "campus-net-autologin",
            self.icons.get(keeper.state) or _make_icon((158, 158, 158)),
            "campus-net-autologin",
            menu=pystray.Menu(
                pystray.MenuItem("立即检测重连", self.on_force, default=True),
                pystray.MenuItem("查流量", self.on_flux),
                pystray.MenuItem("打开认证页", self.on_portal),
                pystray.MenuItem("查看日志", self.on_log),
                pystray.MenuItem("退出", self.on_exit),
            ),
        )

    def refresh(self) -> None:
        """状态回调：换图标颜色 + 更新悬停文字。"""
        img = self.icons.get(self.keeper.state)
        try:
            if img:
                self.icon.icon = img
            self.icon.title = "campus-net-autologin：" + self.keeper.describe_state()
        except Exception:  # noqa: BLE001 托盘刷新失败不影响守护
            pass

    def on_force(self, icon, item) -> None:
        self.keeper.force_evt.set()

    def on_flux(self, icon, item) -> None:
        threading.Thread(target=self._flux_task, daemon=True).start()

    def _flux_task(self) -> None:
        data = self.keeper.fetch_flux()
        if not data:
            data = {"提示": "未获取到数据（可能未登录或未填账号）"}
        msg = "\n".join(f"{k}: {v}" for k, v in data.items())
        self.keeper.log.info("流量信息: %s", msg.replace("\n", "; "))
        try:
            self.icon.notify(msg[:200], "campus-net-autologin 流量信息")
        except Exception:  # noqa: BLE001 通知不可用则仅记录日志
            pass

    def on_portal(self, icon, item) -> None:
        webbrowser.open(self.keeper.cfg["server"])

    def on_log(self, icon, item) -> None:
        try:
            if os.name == "nt":
                os.startfile(LOG_FILE)  # noqa: S606 固定常量路径
            else:
                webbrowser.open(LOG_FILE.as_uri())
        except OSError as exc:
            self.keeper.log.warning("无法打开日志: %s", exc)

    def on_exit(self, icon, item) -> None:
        self.keeper.stop_evt.set()
        self.keeper.force_evt.set()
        try:
            self.icon.stop()
        except Exception:  # noqa: BLE001
            pass


# ---------------- 入口 ----------------

def main() -> None:
    setup_logging()
    log = logging.getLogger("keeper")
    cfg = load_config()
    cfg = ensure_config(cfg)
    if not cfg:
        return
    keeper = Keeper(cfg)
    try:
        tray = Tray(keeper)
    except Exception as exc:  # noqa: BLE001 缺 pystray/Pillow 时降级
        log.info("托盘图标库不可用（%s），以纯后台模式运行", exc)
        tray = None
    if tray:
        threading.Thread(target=keeper.run, daemon=True).start()
        tray.icon.run(setup=lambda ic: setattr(ic, "visible", True))
    else:
        keeper.run()


if __name__ == "__main__":
    main()
