package app

import (
	"os"
	"strings"
	"testing"
	"time"
)

func readFileForTest(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func writeFileForTest(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// 切账号动作日志：p.logf 在桌面是 stdout、在安卓是内存数组（LogsJSON），
// 两者都不进 cnalw.log——2026-11-12 真机踢线验证时抓到「切账号成功但
// 状态日志无行」。AppendEvent 直接往状态日志尾部补一行，事故复盘时
// 与状态迁移在同一份文件里可对齐。

func TestAppendEventWritesToStateLog(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/cnalw.log"
	clock := func() time.Time { return time.Date(2026, 11, 12, 9, 55, 47, 0, time.UTC) }
	if err := AppendEvent(path, clock, "切换账号 alice: 门户确认 v4 已归 alice"); err != nil {
		t.Fatal(err)
	}
	b := readFileForTest(t, path)
	want := "2026-11-12 09:55:47 INFO 切换账号 alice: 门户确认 v4 已归 alice\n"
	if string(b) != want {
		t.Fatalf("状态日志行不符：%q", string(b))
	}
}

func TestAppendEventKeepsExistingLines(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/cnalw.log"
	writeFileForTest(t, path, "旧行\n")
	clock := func() time.Time { return time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC) }
	if err := AppendEvent(path, clock, "新事件"); err != nil {
		t.Fatal(err)
	}
	got := string(readFileForTest(t, path))
	if got != "旧行\n2026-11-12 10:00:00 INFO 新事件\n" {
		t.Fatalf("应在尾部追加、不得覆盖：%q", got)
	}
}

// 行为（2026-12-09）：门户错误原文带换行时不得丢掉整条事件——旧实现
//「含换行一律拒绝」导致切账号失败无日志可查。清洗成单行写入，同时守住
//「消息不能伪造新日志行」。
func TestAppendEventSanitizesNewlineInMessage(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/cnalw.log"
	clock := func() time.Time { return time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC) }
	msg := "第一行\n伪造的第二行\r\n第三行\t带制表"
	if err := AppendEvent(path, clock, msg); err != nil {
		t.Fatalf("含换行的事件应清洗后写入，不应报错: %v", err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	if strings.Count(got, "\n") != 1 || !strings.HasSuffix(got, "\n") {
		t.Fatalf("事件必须是单行（仅结尾一个换行），实际 %q", got)
	}
	if !strings.HasPrefix(got, "2026-11-12 10:00:00 INFO ") {
		t.Fatalf("行格式被破坏：%q", got)
	}
	for _, want := range []string{"第一行", "伪造的第二行", "第三行", "带制表"} {
		if !strings.Contains(got, want) {
			t.Errorf("清洗不得丢内容，缺 %q：%q", want, got)
		}
	}
	if strings.ContainsAny(strings.TrimSuffix(got, "\n"), "\r") {
		t.Fatalf("不得残留回车符：%q", got)
	}
}
