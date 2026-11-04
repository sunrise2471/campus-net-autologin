# -*- coding: utf-8 -*-
"""开机自启：schtasks ONLOGON 注册/注销/查询。

实现要点（Mimosa 合规）：无任何命令字符串拼接——schtasks 以参数数组调用
（shell=False），工作目录切到项目根使 /TR 可用不含引号的裸相对命令。
任务名专用（campus-net-autologin）。仅 Windows；其他平台 no-op
（README 声明 Linux 用 systemd/cron）。
"""
from __future__ import annotations

import os
import subprocess
import sys
from pathlib import Path

TASK_NAME = "campus-net-autologin"
ROOT = Path(__file__).resolve().parent


def _pythonw() -> str:
    py = Path(sys.executable)
    w = py.with_name("pythonw.exe")
    return str(w if w.exists() else py)


def _schtasks(*args: str) -> subprocess.CompletedProcess:
    """schtasks 参数数组调用（shell=False，无字符串拼装）。"""
    return subprocess.run(["schtasks", *args], capture_output=True, text=True,
                          timeout=30, shell=False)


def register() -> bool:
    """注册自启：优先 schtasks ONLOGON；被拒（组策略/权限）退回启动文件夹 .bat。

    2026-11-04 实测：本机 schtasks /Create ONLOGON 返回 Access is denied
    （无需管理员的标准任务也被组策略拒），启动文件夹方案无需任何权限且
    用户级生效——故兜底实际是多数环境的主路径。
    """
    if sys.platform != "win32":
        return False
    pythonw = _pythonw()
    if " " not in pythonw and " " not in str(ROOT):
        prev = os.getcwd()
        try:
            os.chdir(ROOT)
            r = _schtasks("/Create", "/TN", TASK_NAME, "/SC", "ONLOGON",
                          "/TR", "pythonw app_main.py", "/F")
            if r.returncode == 0:
                return True
        finally:
            os.chdir(prev)
    return _register_startup_lnk()


def _register_startup_lnk() -> bool:
    """路径含空格的兜底：shell:startup 放 .bat（写绝对路径，ANSI 安全字符集）。"""
    startup = Path(os.environ.get("APPDATA", "")) / "Microsoft/Windows/Start Menu/Programs/Startup"
    if not startup.is_dir():
        return False
    bat = startup / f"{TASK_NAME}.bat"
    pythonw = _pythonw()
    content = f'@echo off\r\ncd /d "{ROOT}"\r\nstart "" "{pythonw}" app_main.py\r\n'
    try:
        bat.write_text(content, encoding="ascii", errors="ignore")
        return bat.is_file()
    except OSError:
        return False


def unregister() -> bool:
    if sys.platform != "win32":
        return False
    _schtasks("/Delete", "/TN", TASK_NAME, "/F")
    # 兜底方案同步清理
    startup = Path(os.environ.get("APPDATA", "")) / "Microsoft/Windows/Start Menu/Programs/Startup"
    bat = startup / f"{TASK_NAME}.bat"
    if bat.exists():
        try:
            bat.unlink()
        except OSError:
            pass
    return not is_enabled()


def is_enabled() -> bool:
    if sys.platform != "win32":
        return False
    if _schtasks("/Query", "/TN", TASK_NAME).returncode == 0:
        return True
    # 兜底方案同样算"已启用"
    startup = Path(os.environ.get("APPDATA", "")) / "Microsoft/Windows/Start Menu/Programs/Startup"
    return (startup / f"{TASK_NAME}.bat").is_file()
