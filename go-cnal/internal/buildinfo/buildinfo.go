// Package buildinfo 内核版本号的唯一出处。
//
// 为什么单独建包：面板（/state 快照）、安卓 AAR（mobile.KernelVersion）与
// 发布脚本（build.ps1 的 Version 默认值、build-release.ps1 打印）都要报同一个
// 内核版本。版本号散落在多处时，最容易出现「面板说旧版、AAR 是新版」的错配
// （手机跑旧内核却以为已升级）——只留这一个常量，其余全部引用它。
//
// 改版本时同时改 scripts/build.ps1 的 $Version 默认值：buildinfo_test 会读
// 该脚本并断言两者相等，漂移即红。
package buildinfo

// Kernel 内核版本号（唯一出处）。发布脚本按它打 zip 名、面板与安卓按它
// 显示「内核 X」——任何地方不得再手写版本字面量。
const Kernel = "2.5.0-go"
