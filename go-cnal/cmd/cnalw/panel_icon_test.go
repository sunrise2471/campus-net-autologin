package main

import (
	"strings"
	"testing"
)

// 面板图标与托盘/品牌图标同源（盾牌）：favicon、状态 glyph、品牌位
// 统一盾牌路径词汇（与 internal/icondraw 同顶点），不各自画圆。
// 盾牌路径用逗号分隔坐标（无空格），favicon 内嵌与 glyph 构建共用同串。

func TestPanelIconsAreShield(t *testing.T) {
	const shieldPath = "M16,2L28,6L28,18L22,29L16,30L10,29L2,18L2,6Z"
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
	// 状态 glyph：四状态共用盾牌路径词汇（实心/环带/斜杠/心点）。
	for _, want := range []string{shieldPath, "fill-rule"} {
		if !strings.Contains(s, want) {
			t.Errorf("状态 glyph 缺盾牌词汇: %s", want)
		}
	}
}
