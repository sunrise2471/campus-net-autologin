# -*- coding: utf-8 -*-
"""门户兼容性自检（离线，不联网、不发凭据）。

异校适配第一步：抓一次登录响应（浏览器 F12 / 抓包，或门户返回的文本），
把它喂给本工具，看会被判成「成功 / 拒绝 / 瞬态」以及命中哪条规则。

    python compat_check.py "{'success':true,'msg':'ok'}"
    python compat_check.py --file response.txt

判定不符时，在 %LOCALAPPDATA%\\campus-net-autologin\\config.ini
加 [response] 段覆盖词表（见 README「异校适配」），再跑一次验证。
"""
from __future__ import annotations

import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

from keeper import compat_check, load_config  # noqa: E402


def main() -> None:
    args = sys.argv[1:]
    if not args:
        print(__doc__)
        raise SystemExit(2)
    if args[0] == "--file":
        if len(args) < 2:
            print("--file 需要一个响应样本文件路径", file=sys.stderr)
            raise SystemExit(2)
        sample = Path(args[1]).read_text(encoding="utf-8", errors="replace")
    else:
        sample = args[0]
    r = compat_check(sample, load_config())
    print(f"判定: {r['verdict']}")
    print(f"规则: {r['rule']}")
    print(f"细节: {r['detail'] or '(无)'}")
    print(f"瞬态(可重试): {'是' if r['transient'] else '否'}")
    if r["verdict"] == "reject":
        print("\n若这与门户实际结果不符，请按 README「异校适配」配置 [response] 词表后重试。")


if __name__ == "__main__":
    main()
