#!/bin/bash
# 现场取证：手机「浏览器要登录、微信/B站能用」。问题出现时运行：
#   bash scripts/capture-mobile-portal.sh > capture.txt 2>&1
# 输出脱敏后贴出。正常时两个检测域名都应 204、DNS 真实 IP、默认网络 WIFI。
echo "=== 采集时间: $(date '+%Y-%m-%d %H:%M:%S') ==="
echo "--- 1. captive portal 检测（302到门户=弹登录页的根因）---"
for h in connect.rom.miui.com www.gstatic.com; do
  echo "[$h]"
  adb shell curl -s -D - -o /dev/null --max-time 5 "http://$h/generate_204" 2>&1 | head -6
done
echo "--- 2. DNS 解析（fake-ip 28./198.18.=被代理劫持）---"
adb shell ping -c 1 -W 2 www.baidu.com 2>&1 | head -2
echo "--- 3. 默认网络（135 类 WIFI / 蜂窝）---"
adb shell dumpsys connectivity 2>/dev/null | grep -m1 "Active default network"
echo "--- 4. 门户登录页可达 ---"
adb shell curl -s -o /dev/null -w "code=%{http_code} redirect=%{redirect_url}\n" --max-time 6 "http://a.stu.edu.cn/ac_portal/default/pc.html" 2>&1
echo "--- 5. App 内核状态 ---"
adb shell am start -n dev.cnal.m0/dev.cnal.m0.PanelActivity >/dev/null 2>&1
sleep 2
adb shell uiautomator dump //sdcard/_cap.xml >/dev/null 2>&1
adb pull //sdcard/_cap.xml "C:/Users/abc/AppData/Local/Temp/_cap.xml" >/dev/null 2>&1
python - <<'PY' 2>/dev/null
import re
s=open(r'C:/Users/abc/AppData/Local/Temp/_cap.xml',encoding='utf-8',errors='ignore').read()
for t in [m.group(1) for m in re.finditer(r'text="([^"]+)"',s)]:
    if any(k in t for k in ['在线','不可达','认证','DNS','内核','出口','账号','代理']): print(t)
PY
adb shell rm -f //sdcard/_cap.xml >/dev/null 2>&1
echo "=== 完成 ==="
