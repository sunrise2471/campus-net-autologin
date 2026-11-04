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
ACCENT = "#e8eaed"
MONO = ("Consolas", 11)  # 遥测数字
DISPLAY = ("Microsoft YaHei UI", 10)
DISPLAY_BOLD = ("Microsoft YaHei UI", 22, "bold")
DISPLAY_SMALL = ("Microsoft YaHei UI", 9)
