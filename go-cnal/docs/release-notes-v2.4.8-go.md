# v2.4.8-go — 图标与面板重做（夜间仪表盘）

## 变更

- **图标根因修复**：旧盾牌用「八边形 + 顶点圆弧」的 SDF，圆角弧线被算进图形
  内部（256px 下 136 个内部半透明像素，小尺寸边缘发虚）；着色把非预乘 RGB
  写进预乘 `image.RGBA`，抗锯齿边缘出现紫/黄毛边。现改为平顶、圆角肩、收尖底
  的三次贝塞尔轮廓 + SDF，着色改 `image.NRGBA`。
- **托盘/exe 图标多尺寸**：托盘 ICO 放 32/40/48/64/96，exe 放
  16/20/24/32/40/48/64/96/256。systray 用 `LoadImage(LR_DEFAULTSIZE)` 按
  `SM_CXICON` 选帧；100% DPI 仍是 32→16 的系统缩放（库限制），125%+ 用原生帧。
- **面板重排**：状态卡改为「盾徽章 + 状态词 + 更新时间 + 主操作」的英雄卡；
  流量卡做 8px 轨道 + 等宽读数；门户路径/会话探针/免会话检测收进「详细诊断」
  折叠；设置页按账号/网络/免认证/高级分组。420×760 常见真实状态单屏。
- **修复 `[hidden]` 失效**：`.tabs`/`.actions` 的 `display` 覆盖了 UA 的
  `[hidden]`，首跑页会露出「切账号/立即检测重连」等未接线按钮；现加全局
  `[hidden]{display:none!important}`。
- **修复 0% 流量显示 `NaN%`**：`FluxUsageView.Percent` 去掉 `omitempty`，
  0 也下发；面板对旧内核缺字段做兜底，未知进度不再谎报 `aria-valuenow=0`。
- **首跑模式**：补一次 `/state` 刷新，状态卡显示「首次配置」而不是一直
  「正在读取…」；隐藏运行期流量/诊断/网络/免认证/高级卡片。
- **Android 0.1.5（versionCode 6）**：新增自适应启动图标（石墨底 + 盾牌）与
  12+ 启动画面、深色主题、通知栏单色盾牌、`colorAccent` 统一为 accent；
  WebView 背景与面板同色，不白闪。

## 验证

- `go vet ./...` 通过。
- `go test ./... -count=1` 全包通过（含新增 ICO 边界、0% 流量、16px 心点、
  缓存命中、盾形无内部发丝/边缘色相回归）。
- `python -I scripts/panel_a11y_verify.py`：18 passed, 0 failed（含 420×760
  真实状态单屏、0%、首跑模式、触屏 44px）。
- `python -I scripts/panel_channels_verify.py`：5 passed, 0 failed。
- Android `:app:testDebugUnitTest`、`:app:assembleDebug`、`:app:assembleRelease` 通过；
  0.1.1 已在 API 35 模拟器安装启动（release APK 为 arm64，模拟器验证用 x86_64
  debug 壳，仅 ABI 不同）。0.1.5 增加凭据状态行：区分「未保存」与「已保存但
  Keystore 解不开」，并在启动前拦截提示重新保存；凭据写入改同步 `commit()` +
  写完回读；新增「从 PC 导入凭据」一次性迁移（app 外部目录 JSON，导入后即删）。

## 已知边界

- 100% DPI 托盘图标仍由 Windows 把 32px 缩到 16px（systray 的
  `LR_DEFAULTSIZE` 不选小图标帧）；本次已把形状与抗锯齿修干净，但未改
  systray 库本身。
- Android 12+ 启动画面图标未逐项截图；深色主题已在模拟器目视确认。

## 安装

解压 `go-cnal-2.4.8-go-win64.zip`，运行：

```powershell
powershell -ExecutionPolicy Bypass -File scripts\install.ps1
```

用户级安装，不需要管理员权限。
