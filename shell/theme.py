# -*- coding: utf-8 -*-
"""工业仪表调色板（暗色默认、CSS 变量式集中定义）。

面板与辅助窗口（流量/日志）共用同一套配色，保证视觉一致。
原先这些常量写在 shell/app.py 里，辅助窗口要复用就得反向 import 面板，
故抽到独立模块（面板与窗口都只依赖本文件，无循环依赖）。
"""
from __future__ import annotations

BG = "#14161a"          # 底色：近黑，带一点冷
PANEL = "#1d2026"       # 面板
PANEL_EDGE = "#2a2e36"
FG = "#e8eaed"          # 主文字
FG_DIM = "#8b919b"      # 次级文字
MONO = ("Consolas", 11)  # 遥测数字
DISPLAY = ("Microsoft YaHei UI", 10)
DISPLAY_BOLD = ("Microsoft YaHei UI", 22, "bold")
DISPLAY_SMALL = ("Microsoft YaHei UI", 9)


def apply_dark_ttk(root) -> None:
    """ttk 控件暗色化：输入框/下拉框/滚动条与面板同底同字。

    根因修复（用户截图）：Desk 与面板是两个 Tk 根，样式按根生效——
    只给面板根应用时，Desk 里的日志窗滚动条仍是浅色原生条，
    悬在暗色窗口右侧像贴了张便利贴。两个根都必须过这里。
    """
    import tkinter as tk  # noqa: F401  调用方传入的是 Tk/Toplevel 根
    from tkinter import ttk
    st = ttk.Style(root)
    try:
        st.theme_use("clam")
    except tk.TclError:
        pass
    st.configure("TEntry", fieldbackground=PANEL, foreground=FG,
                 insertcolor=FG, bordercolor=PANEL_EDGE, lightcolor=PANEL,
                 darkcolor=PANEL)
    st.configure("TCombobox", fieldbackground=PANEL, background=PANEL,
                 foreground=FG, arrowcolor=FG, selectbackground=PANEL,
                 selectforeground=FG, bordercolor=PANEL_EDGE,
                 lightcolor=PANEL, darkcolor=PANEL)
    st.map("TCombobox", fieldbackground=[("readonly", PANEL)],
           foreground=[("readonly", FG)])
    st.configure("TScrollbar", background="#3a4048", troughcolor=PANEL,
                 bordercolor=PANEL, lightcolor=PANEL, darkcolor=PANEL,
                 arrowcolor=FG_DIM, arrowsize=12)
    st.map("TScrollbar", background=[("active", "#4a525c")])
