package keeper

import "time"

// NewDaemon 造一台守护：所有探测/登录缝默认 nil（装配层接线），
// 时钟与展示字段有可用默认值——测试只覆盖需要的缝。
// 从 daemon.go 拆出（2026-12-09，守 2 万字节提交闸）。
func NewDaemon(freeWindows string) *Daemon {
	d := &Daemon{
		FreeWindows:      ParseFreeWindows(freeWindows),
		freeText:         freeWindows,
		Now:              time.Now,
		LocalMinute:      func() int { t := time.Now(); return t.Hour()*60 + t.Minute() },
		marks:            DefaultResponseMarks(),
		rejectBackoff:    defaultRejectBackoff,
		transientBackoff: defaultTransientBackoff,
		fluxPollInterval: defaultFluxPollInterval,
		fluxWarner:       newFluxWarner(defaultFluxWarnAt, defaultFluxCriticalAt),
		channelLastLogin: map[string]time.Time{},
	}
	d.autoReconnect.Store(true) // Python DEFAULTS auto_reconnect=true
	return d
}