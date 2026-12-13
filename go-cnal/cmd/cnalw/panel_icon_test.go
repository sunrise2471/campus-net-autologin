package main

import (
	"strings"
	"testing"
)

// 面板图标与托盘/品牌图标同源（盾牌）：favicon、状态 glyph、品牌位
// 统一盾牌路径词汇（与 internal/icondraw 同形：平顶圆角肩收尖底），
// 不各自画圆。路径用逗号分隔坐标（无空格），favicon 内嵌与 glyph 构建共用同串。

func TestPanelIconsAreShield(t *testing.T) {
	const shieldPath = "M6.5,4L25.5,4C27.2,4,28,4.8,28,6.5L28,14.5C28,21.2,23.8,26.4,16,30C8.2,26.4,4,21.2,4,14.5L4,6.5C4,4.8,4.8,4,6.5,4Z"
	page := panelPage()
	// favicon：内嵌 SVG 盾牌轮廓。
	if !strings.Contains(page, shieldPath) {
		t.Error("favicon 应为盾牌路径")
	}
	// 品牌位：顶部盾牌符号 + 产品名（与 exe 图标呼应）。
	if !strings.Contains(page, `class="brand"`) {
		t.Error("面板缺品牌位")
	}

	s := panelJS()
	// 状态 glyph：四状态共用盾牌路径词汇（实心/环带描边/斜杠/心点），
	// 环带用描边圆角工艺（与 icondraw 圆角多边形同源）。
	for _, want := range []string{shieldPath, "stroke-linejoin"} {
		if !strings.Contains(s, want) {
			t.Errorf("状态 glyph 缺盾牌词汇: %s", want)
		}
	}
}
