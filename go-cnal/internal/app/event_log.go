package app

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// AppendEvent 往状态日志尾部补一条动作事件（切账号、手动重连等）。
// 与 TransitionLogger 同一份文件、同一行格式，事故复盘时不用再翻内存日志。
//
// now 由调用方注入：桌面 time.Now（系统本地），安卓 tzNow（gomobile 无 TZ，
// 直接 time.Now 会打 UTC）。消息先清洗成单行再写入：换行/控制字符替换为
// 空格——旧实现「含换行一律拒绝」，门户返回的错误原文带换行时整条事件被
// 丢弃，切换失败无日志可查（2026-12-09）。单行化仍守住「不能伪造日志行」。
func AppendEvent(path string, now func() time.Time, msg string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "%s INFO %s\n", now().Format("2006-01-02 15:04:05"), sanitizeEventMsg(msg))
	return err
}

// sanitizeEventMsg 把事件消息压成单行：\r \n \t 与其它控制字符一律替换成
// 空格。只保留可打印内容——日志行结构（时间 + 级别 + 消息）不可被消息内容
// 破坏，也不丢掉整条现场。
func sanitizeEventMsg(msg string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' || r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, msg)
}

// EventClock 状态事件时钟缝：默认系统本地时间；安卓 mobile.Start 覆盖成
// tzNow（gomobile 无 TZ，time.Now 会打 UTC）。与 TransitionLogger 同源。
var eventClock = time.Now

func SetEventClock(f func() time.Time) {
	if f != nil {
		eventClock = f
	}
}

// EventClock 供组合根取当前事件时钟（AppendEvent 的 now 参数）。
func EventClock() func() time.Time { return eventClock }
