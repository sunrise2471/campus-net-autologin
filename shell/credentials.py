# -*- coding: utf-8 -*-
"""凭据存储：Windows 凭据管理器（keyring）存密码，config.ini 只存占位。

降级链：keyring 不可用（异常 Linux 环境）→ 明文 ini（README 声明）。
兼容迁移：读到旧版明文密码时自动迁入凭据管理器并擦除 ini 中的明文。
"""
from __future__ import annotations

import configparser

from .keeper_paths import read_ini, CONFIG_FILE, write_ini

SERVICE = "campus-net-autologin"
PLACEHOLDER = "<keyring>"


def _keyring():
    import keyring
    return keyring


def load_password(username: str) -> str:
    """优先凭据管理器；兼容旧明文 ini 并自动迁移。

    迁移前提：ini 中同时记录的 username 与查询的 username 一致——
    否则任何未注册账号的查询都会把别人的密码"张冠李戴"迁到自己名下
    （2026-11-04 02:39 冒烟测试实测事故：真实密码被迁到测试 key 下）。
    """
    try:
        pwd = _keyring().get_password(SERVICE, username)
        if pwd:
            return pwd
    except Exception:  # noqa: BLE001 keyring 后端异常时降级
        pass
    ini = read_ini()
    ini_user = (ini.get("keeper", "username", fallback="") or "").strip()
    legacy = (ini.get("keeper", "password", fallback="") or "").strip()
    if ini_user and username == ini_user and legacy and legacy != PLACEHOLDER:
        try:
            save_password(username, legacy)  # 迁移进凭据管理器
        except Exception:  # noqa: BLE001
            return legacy  # 迁移失败则继续用明文（不阻塞登录）
        # 擦除 ini 明文 → 占位
        if ini.has_section("keeper"):
            ini.set("keeper", "password", PLACEHOLDER)
            write_ini(ini)
        return legacy
    return ""


def save_password(username: str, password: str) -> None:
    _keyring().set_password(SERVICE, username, password)


def migrate_ini_placeholder(cfg: dict) -> dict:
    """keeper 启动装配用：cfg['password'] 为明文时迁移并返回占位后的 cfg。"""
    pwd = cfg.get("password", "")
    if pwd and pwd != PLACEHOLDER:
        try:
            save_password(cfg["username"], pwd)
            cfg["password"] = PLACEHOLDER
            parser = configparser.ConfigParser(interpolation=None)
            parser["keeper"] = {k: str(v) for k, v in cfg.items()}
            write_ini(parser)
        except Exception:  # noqa: BLE001 凭据管理器失败则维持明文
            pass
    elif pwd == PLACEHOLDER:
        real = load_password(cfg["username"])
        if real:
            cfg["password"] = real
    return cfg


if __name__ == "__main__":
    import sys
    if len(sys.argv) == 4 and sys.argv[1] == "set":
        save_password(sys.argv[2], sys.argv[3])
        print("已存入凭据管理器")
    elif len(sys.argv) == 3 and sys.argv[1] == "get":
        print(load_password(sys.argv[2]) or "(空)")
    elif len(sys.argv) == 3 and sys.argv[1] == "del":
        _keyring().delete_password(SERVICE, sys.argv[2])
        print("已删除")
    else:
        print("用法: python credentials.py set|get|del <username> [password]")
    _ = CONFIG_FILE
