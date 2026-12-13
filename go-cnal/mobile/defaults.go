package mobile

import "cnal/internal/protocol"

// DefaultLoginPath 安卓首配写 config.ini 用：默认端点唯一出处在 protocol，
// Kotlin 不再抄字面量。
func DefaultLoginPath() string { return protocol.DefaultLoginPath }
