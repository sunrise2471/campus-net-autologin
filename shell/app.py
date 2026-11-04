# -*- coding: utf-8 -*-
"""campus-net-autologin 外壳：工业仪表风主窗口（tkinter）。

设计方向：industrial instrument —— 单屏无滚动、状态即主视觉、暗色默认、
等宽遥测数字、克制动效（仅状态切换一次过渡）。它不是"漂亮面板"，
是设备指示灯：每一帧都在回答"系统正常吗"。

驱动：Kernel 抽象（shell/kernel_api.py）。开发期用 MockKernel，
接入期换 RealKernel，外壳代码零改动。
"""
from __future__ import annotations

import sys
import tkinter as tk
from tkinter import messagebox, ttk

from .kernel_api import STATE_COLORS, STATE_LABELS  # noqa: E402
from .keeper_paths import LOG_FILE as keeper_log_path  # noqa: E402

# ---- 工业仪表调色板（暗色默认，CSS 变量式集中定义） ----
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


class Shell(tk.Tk):
    """主窗口：状态仪表 + 操作区 + 设置表单（隐藏式）。"""

    def __init__(self, kernel, desk=None) -> None:
        super().__init__()
        self.kernel = kernel
        self.desk = desk
        self._last_state = None
        self.title("campus-net-autologin")
        self.configure(bg=BG)
        self.geometry("420x520")
        self.resizable(False, False)
        self.attributes("-topmost", False)
        self._build()
        self._banner = None
        if getattr(kernel, "needs_setup", False):
            self._enter_wizard()
        self._poll()

    # ---------------- 布局 ----------------

    def _build(self) -> None:
        pad = {"padx": 20, "pady": (0, 0)}

        # 状态仪表（主视觉：色块 + 大字状态 + 细节行）
        self.card = tk.Frame(self, bg=PANEL, highlightbackground=PANEL_EDGE,
                             highlightthickness=1)
        self.card.pack(fill="x", padx=20, pady=(20, 12))
        self.lamp = tk.Canvas(self.card, width=18, height=18, bg=PANEL,
                              highlightthickness=0)
        self.lamp.pack(anchor="w", padx=16, pady=(14, 0))
        self.state_text = tk.Label(self.card, text="—", font=DISPLAY_BOLD,
                                   bg=PANEL, fg=FG, anchor="w")
        self.state_text.pack(fill="x", padx=14)
        self.detail_text = tk.Label(self.card, text="", font=DISPLAY_SMALL,
                                    bg=PANEL, fg=FG_DIM, anchor="w")
        self.detail_text.pack(fill="x", padx=16, pady=(0, 14))

        # 遥测条（等宽数字：周期/退避）
        self.telemetry = tk.Label(self, text="", font=MONO, bg=BG, fg=FG_DIM,
                                  anchor="w")
        self.telemetry.pack(fill="x", padx=22)

        # 操作区
        btns = tk.Frame(self, bg=BG)
        btns.pack(fill="x", padx=20, pady=(14, 6))
        self.btns = btns  # 向导退出时用于 pack(before=) 恢复布局
        self._button(btns, "立即检测重连", self._on_force).pack(
            side="left", expand=True, fill="x", padx=(0, 6))
        self._button(btns, "查流量", self._on_flux).pack(
            side="left", expand=True, fill="x", padx=(6, 0))

        # 设置表单（T2/T3：换密码/换学校）
        form = tk.LabelFrame(self, text=" 设置 ", font=DISPLAY, bg=BG, fg=FG_DIM,
                             highlightbackground=PANEL_EDGE, bd=0)
        form.pack(fill="x", padx=20, pady=(14, 0))
        self._labeled(form, "账号", "e_user", 0)
        self._labeled(form, "密码", "e_pwd", 1, show="•")
        self._labeled(form, "服务器", "e_server", 2)
        row = tk.Frame(form, bg=BG)
        row.grid(row=3, column=0, columnspan=2, sticky="ew", padx=12, pady=(2, 12))
        self._button(row, "保存并立即测试", self._on_save_test).pack(
            side="left", expand=True, fill="x", padx=(0, 6))
        self._button(row, "打开日志", self._on_log).pack(
            side="left", expand=True, fill="x", padx=(6, 0))
        form.columnconfigure(1, weight=1)

        # 底部：透明度声明行
        tk.Label(self, text="仅自动化本人账号登录 · 不绕过任何计费限制",
                 font=DISPLAY_SMALL, bg=BG, fg=FG_DIM).pack(side="bottom", pady=8)

    def _labeled(self, parent, text, attr, row, show=None):
        tk.Label(parent, text=text, font=DISPLAY, bg=BG, fg=FG_DIM).grid(
            row=row, column=0, sticky="w", padx=(12, 6), pady=4)
        e = ttk.Entry(parent, show=show, font=DISPLAY)
        e.grid(row=row, column=1, sticky="ew", padx=(0, 12), pady=4)
        setattr(self, attr, e)

    def _button(self, parent, text, cmd):
        b = tk.Button(parent, text=text, command=cmd, font=DISPLAY,
                      bg=PANEL, fg=FG, activebackground=PANEL_EDGE,
                      activeforeground=FG, relief="flat", bd=0,
                      highlightthickness=1, highlightbackground=PANEL_EDGE,
                      cursor="hand2", pady=5)
        return b

    # ---------------- 首配向导（T1 流失点） ----------------

    def _enter_wizard(self):
        self._banner = tk.Label(
            self, text="首次配置：填写下方账号 → 保存并立即测试，通过后自动开始守护",
            font=DISPLAY, bg="#7a4f01", fg="#ffe9c2", anchor="w", padx=14, pady=8)
        self._banner.pack(fill="x", padx=20, pady=(20, 0), before=self.btns)
        self.card.pack_forget()          # 向导期隐藏状态仪表（还没有守护）
        self.telemetry.pack_forget()
        self.e_server.delete(0, "end")
        self.e_server.insert(0, "https://a.stu.edu.cn")  # 文档默认值
        self.e_user.focus_set()

    def _exit_wizard(self):
        if self._banner is not None:
            self._banner.destroy()
            self._banner = None
        self.card.pack(fill="x", padx=20, pady=(20, 12), before=self.btns)
        self.telemetry.pack(fill="x", padx=22, before=self.btns)
        self._last_state = None  # 强制下次 poll 重绘状态

    # ---------------- 状态渲染（克制动效：仅切换时一次颜色过渡） ----------------

    def _poll(self):
        snap = self.kernel.snapshot()
        state = snap["state"]
        color = STATE_COLORS.get(state, FG_DIM)
        label = STATE_LABELS.get(state, state)

        if state != self._last_state:
            self._last_state = state
            self.state_text.config(text=label, fg=color)
            # 指示灯：外圈描边 + 实心（设备灯语义）
            self.lamp.delete("all")
            self.lamp.create_oval(2, 2, 16, 16, outline=color, width=2)
            self.lamp.create_oval(5, 5, 13, 13, fill=color, outline="")
            self.card.config(highlightbackground=color)
            self.state_text.update_idletasks()

        detail = snap.get("detail") or ""
        remain = snap.get("reject_remaining") or 0
        if remain:
            detail = f"{detail} · {int(remain)}s 后重试" if detail else f"{int(remain)}s 后重试"
        self.detail_text.config(text=detail)
        self.telemetry.config(text=f"PROBE_INTERVAL {snap['interval']}s")

        self.after(500, self._poll)

    # ---------------- 操作（Command 接口） ----------------

    def _on_force(self):
        self.kernel.force_reconnect()

    def _on_flux(self):
        if self.desk is not None:
            # 与托盘同一实现（Desk 独立 Tk 线程，取数不阻塞面板）
            self.desk.post("flux", kernel=self.kernel)
            return
        data = self.kernel.fetch_flux()
        text = "\n".join(f"{k}：{v}" for k, v in data.items())
        messagebox.showinfo("流量信息", text, parent=self)

    def _on_save_test(self):
        user = self.e_user.get().strip()
        pwd = self.e_pwd.get()
        server = self.e_server.get().strip()
        if not user or not server:
            messagebox.showwarning("缺信息", "账号和服务器必填", parent=self)
            return
        ok, msg = self.kernel.test_credentials(user, pwd, server)
        if not ok:
            messagebox.showerror("测试失败", msg or "未知错误", parent=self)
            return
        self.kernel.save_credentials(user, pwd, server)
        extra = ""
        if hasattr(self.kernel, "apply_credentials"):
            started, start_msg = self.kernel.apply_credentials()
            if not started:
                messagebox.showerror("已保存但守护未启动", start_msg, parent=self)
                return
            extra = f"\n{start_msg}"
            self._exit_wizard()
        messagebox.showinfo("已保存", (msg or "凭据校验通过") + extra, parent=self)

    def _on_log(self):
        if self.desk is not None:
            self.desk.post("log", path=keeper_log_path())
            return
        log = keeper_log_path()
        try:
            import os
            if os.name == "nt":
                os.startfile(log)  # noqa: S606 固定路径
            else:
                import webbrowser
                webbrowser.open(log.as_uri())
        except OSError:
            messagebox.showerror("无法打开", f"日志不存在或无关联程序：\n{log}", parent=self)


def main() -> None:
    from .kernel_api import MockKernel  # 仅 dev 独立运行用
    kernel = MockKernel()
    Shell(kernel).mainloop()


if __name__ == "__main__":
    main()
