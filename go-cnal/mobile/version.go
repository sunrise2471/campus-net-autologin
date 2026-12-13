package mobile

import "cnal/internal/buildinfo"

// KernelVersion 返回内核版本（AAR 导出，Kotlin 壳在关于/设置页显示）。
//
// 不在这里再写一遍版本号：AAR 与 Windows 面板必须报同一个内核版本，否则
// 用户无法判断手机上跑的是不是最新内核（2026-12 双端版本错配事故的防线）。
func KernelVersion() string { return buildinfo.Kernel }
