package main

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"cnal/internal/icondraw"
)

// 托盘图标：状态色盾牌，PNG-in-ICO（Vista+ 支持），纯 stdlib 生成——
// 托盘不引图像库。测试守契约：合法 ICO 头 + 多尺寸帧 + 内嵌 PNG 解码回状态色。

// 行为：stateIcon 产出合法多帧 ICO（覆盖托盘各 DPI），每帧 PNG 可解码、中心不透明。
func TestStateIconIsMultiFramePngInIco(t *testing.T) {
	ico, err := stateIcon("#4f9d63")
	if err != nil {
		t.Fatalf("生成失败: %v", err)
	}
	if len(ico) < 6 || ico[2] != 1 || ico[3] != 0 {
		t.Fatalf("ICO 头非法: % x", ico[:6])
	}
	count := int(ico[4]) | int(ico[5])<<8
	if count != len(trayIconSizes) {
		t.Fatalf("帧数=%d，期望 %d（多尺寸托盘图标）", count, len(trayIconSizes))
	}
	for _, size := range trayIconSizes {
		pngPart, err := icondraw.DecodeICOFrame(ico, size)
		if err != nil {
			t.Fatalf("%dpx 帧缺失: %v", size, err)
		}
		if !bytes.HasPrefix(pngPart, []byte{0x89, 'P', 'N', 'G'}) {
			t.Fatalf("%dpx 帧不是 PNG", size)
		}
		img, err := png.Decode(bytes.NewReader(pngPart))
		if err != nil {
			t.Fatalf("%dpx 帧解码失败: %v", size, err)
		}
		if b := img.Bounds(); b.Dx() != size || b.Dy() != size {
			t.Errorf("%dpx 帧实际 %dx%d", size, b.Dx(), b.Dy())
		}
		center := size / 2
		if _, _, _, a := img.At(center, center).RGBA(); a>>8 != 255 {
			t.Errorf("%dpx 中心像素应为不透明，实际 alpha=%d", size, a>>8)
		}
		if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
			t.Errorf("%dpx 角落像素应透明", size)
		}
	}
}

// 行为：非法色值 → 明确报错（托盘不静默退黑块）。
func TestStateIconRejectsBadColor(t *testing.T) {
	if _, err := stateIcon("not-a-color"); err == nil {
		t.Fatal("非法色值必须报错")
	}
}

// 可视检查辅助：CNAL_ICON_DUMP 非空时把各状态图标落盘到项目 docs/screenshots
// 供人眼看（默认跳过；路径是包内固定相对路径，不拼外部输入）。
func TestDumpStateIconsForReview(t *testing.T) {
	if os.Getenv("CNAL_ICON_DUMP") == "" {
		t.Skip("CNAL_ICON_DUMP 未设置，跳过可视导出")
	}
	dir := filepath.Join("..", "..", "docs", "screenshots")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, sc := range map[string][2]string{
		"online":   {"#4f9d63", "solid"},
		"offline":  {"#d1913f", "ring"},
		"rejected": {"#d05f52", "ring_slash"},
		"idle":     {"#8b919b", "lamp"},
	} {
		ico, err := stateIconShape(sc[0], sc[1])
		if err != nil {
			t.Fatalf("%s 生成失败: %v", name, err)
		}
		pngPart, err := icondraw.DecodeICOFrame(ico, 32)
		if err != nil {
			t.Fatalf("%s 取 32px 帧失败: %v", name, err)
		}
		p := filepath.Join(dir, "tray-icon-"+name+".png")
		if err := os.WriteFile(p, pngPart, 0o644); err != nil {
			t.Fatalf("%s 落盘失败: %v", name, err)
		}
		t.Logf("导出: %s", p)
	}
}
