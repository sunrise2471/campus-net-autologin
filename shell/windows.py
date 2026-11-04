# -*- coding: utf-8 -*-
"""辅助窗口：流量信息窗与日志窗（暗色等宽，与面板同风格）。

设计要点：
- 日志窗 tail 末尾若干行，每 2s 自动刷新并滚到最新；不用记事本（太原始）。
- 流量窗由 Desk 在后台线程取数后填充，先显示"查询中…"，避免无反馈。
"""
from __future__ import annotations

import os
import tkinter as tk
from tkinter import ttk
from pathlib import Path

from .theme import BG, PANEL, PANEL_EDGE, FG, FG_DIM, DISPLAY, DISPLAY_SMALL, MONO

LOG_TAIL_LINES = 400      # 日志窗保留的末尾行数
LOG_REFRESH_MS = 2000     # 日志自动刷新间隔


def tail_lines(path: Path, max_lines: int = LOG_TAIL_LINES) -> list[str]:
    """读文件末尾 max_lines 行（大文件不整体读入）。"""
    try:
        size = path.stat().st_size
    except OSError:
        return []
    block = 64 * 1024
    with path.open("rb") as fh:
        if size > block:
            fh.seek(size - block)
            fh.readline()  # 丢弃可能被截断的首行
        data = fh.read()
    text = data.decode("utf-8", errors="replace")
    lines = text.splitlines()
    return lines[-max_lines:] if len(lines) > max_lines else lines


class FluxWindow(tk.Toplevel):
    """流量信息窗：标题「流量信息」，内容为 kernel.fetch_flux() 的键值表。"""

    def __init__(self, master) -> None:
        super().__init__(master)
        self.title("流量信息")
        self.configure(bg=BG)
        self.geometry("380x260")
        self.resizable(False, False)
        self.attributes("-topmost", True)
        self._ready = False
        self._text = tk.Text(self, bg=PANEL, fg=FG, font=DISPLAY,
                             relief="flat", wrap="word", height=9)
        self._text.pack(fill="both", expand=True, padx=14, pady=14)
        self._hint = tk.Label(self, text="查询中…", font=DISPLAY_SMALL,
                              bg=BG, fg=FG_DIM)
        self._hint.pack(side="bottom", pady=(0, 10))

    def set_result(self, data: dict) -> None:
        """填充结果并进入就绪态。"""
        body = "\n".join(f"{k}：{v}" for k, v in data.items())
        self._text.configure(state="normal")
        self._text.delete("1.0", "end")
        self._text.insert("1.0", body or "（无数据）")
        self._text.configure(state="disabled")
        self._hint.configure(text="", fg=FG_DIM)
        self._ready = True

    def set_error(self, message: str) -> None:
        """取数失败也要给用户看见（静默失败是最糟的排障体验）。"""
        self._text.configure(state="normal")
        self._text.delete("1.0", "end")
        self._text.insert("1.0", f"查询失败：{message}")
        self._text.configure(state="disabled")
        self._hint.configure(text="", fg=FG_DIM)
        self._ready = True

    def has_result(self) -> bool:
        return self._ready

    def content(self) -> str:
        return self._text.get("1.0", "end-1c")


class LogWindow(tk.Toplevel):
    """日志窗：末尾若干行 + 定时自动刷新 + 自动滚到最新。"""

    def __init__(self, master, path: Path) -> None:
        super().__init__(master)
        self.path = Path(path)
        self.title(f"日志 · {self.path.name}")
        self.configure(bg=BG)
        self.geometry("760x460")
        self.minsize(420, 260)
        self._text = tk.Text(self, bg=PANEL, fg=FG, font=MONO,
                             relief="flat", wrap="none", state="disabled")
        ybar = ttk.Scrollbar(self, orient="vertical", command=self._text.yview)
        self._text.configure(yscrollcommand=ybar.set)
        ybar.pack(side="right", fill="y")
        self._text.pack(side="left", fill="both", expand=True,
                        padx=(14, 0), pady=14)

        bar = tk.Frame(self, bg=BG)
        bar.pack(fill="x", side="bottom", pady=(0, 12))
        tk.Button(bar, text="用记事本打开", command=self._open_in_editor,
                  font=DISPLAY, bg=PANEL, fg=FG, activebackground=PANEL_EDGE,
                  activeforeground=FG, relief="flat", bd=0,
                  highlightthickness=1, highlightbackground=PANEL_EDGE,
                  cursor="hand2", pady=4).pack(side="left", padx=(14, 6))
        tk.Button(bar, text="刷新", command=self.refresh, font=DISPLAY,
                  bg=PANEL, fg=FG, activebackground=PANEL_EDGE,
                  activeforeground=FG, relief="flat", bd=0,
                  highlightthickness=1, highlightbackground=PANEL_EDGE,
                  cursor="hand2", pady=4).pack(side="left", padx=(0, 6))
        tk.Label(bar, text=str(self.path), font=DISPLAY_SMALL, bg=BG,
                 fg=FG_DIM, anchor="w").pack(side="left", fill="x",
                                             expand=True, padx=(6, 14))
        self._after_id = None
        self.refresh()
        self._schedule()

    def _schedule(self) -> None:
        self._after_id = self.after(LOG_REFRESH_MS, self._tick)

    def _tick(self) -> None:
        self.refresh()
        self._schedule()

    def refresh(self) -> None:
        """重新读日志尾部并滚到最新。"""
        lines = tail_lines(self.path)
        body = "\n".join(lines)
        self._text.configure(state="normal")
        self._text.delete("1.0", "end")
        self._text.insert("1.0", body or "（日志为空或尚未生成）")
        self._text.configure(state="disabled")
        self._text.see("end")

    def content(self) -> str:
        return self._text.get("1.0", "end-1c")

    def _open_in_editor(self) -> None:
        """兜底：仍允许用系统默认程序打开（用户习惯 + 排障时看原始文件）。"""
        try:
            if os.name == "nt":
                os.startfile(self.path)  # noqa: S606
            else:
                import webbrowser
                webbrowser.open(self.path.as_uri())
        except OSError as exc:
            self._hint = tk.Label(self, text=f"无法打开：{exc}", font=DISPLAY_SMALL,
                                  bg=BG, fg=FG_DIM)
            self._hint.pack(side="bottom", pady=(0, 10))

    def destroy(self) -> None:
        if self._after_id is not None:
            try:
                self.after_cancel(self._after_id)
            except Exception:  # noqa: BLE001
                pass
            self._after_id = None
        super().destroy()
