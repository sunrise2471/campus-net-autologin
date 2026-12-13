package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"cnal/internal/icondraw"
)

// UI③形状区分（规格 §13.2：颜色不得是唯一载体）——四态图标各有形状：
// online=实心盾、offline/portal_down=盾环、rejected=盾环+斜杠、
// free_window/paused/starting=盾环+心点（Python 守护状态灯同款）。

// iconFrame 取 stateIconShape 生成 ICO 中指定尺寸帧并解码。
func iconFrame(t *testing.T, shape string, size int) image.Image {
	t.Helper()
	ico, err := stateIconShape("#4f9d63", shape)
	if err != nil {
		t.Fatalf("%s 生成失败: %v", shape, err)
	}
	pngPart, err := icondraw.DecodeICOFrame(ico, size)
	if err != nil {
		t.Fatalf("%s 取 %dpx 帧失败: %v", shape, size, err)
	}
	img, err := png.Decode(bytes.NewReader(pngPart))
	if err != nil {
		t.Fatalf("%s 解码失败: %v", shape, err)
	}
	return img
}

// 行为：stateIconShape 各形状像素覆盖率两两不同，实心明显多于三种环状态
// （具体顺序随几何微调变化，不把某次实测的排序钉成契约；只守"可区分"）。
func TestIconShapesAreDistinct(t *testing.T) {
	coverage := map[string]int{}
	for _, shape := range []string{"solid", "ring", "ring_slash", "lamp"} {
		img := iconFrame(t, shape, 32)
		n := 0
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if _, _, _, a := img.At(x, y).RGBA(); a > 0 {
					n++
				}
			}
		}
		coverage[shape] = n
	}
	seen := map[int]string{}
	for shape, n := range coverage {
		if other, ok := seen[n]; ok {
			t.Errorf("%s 与 %s 覆盖率相同(%d)，形状不可区分", shape, other, n)
		}
		seen[n] = shape
	}
	ring := coverage["ring"]
	if coverage["solid"] <= ring+50 {
		t.Errorf("实心(%d)应明显多于环(%d)", coverage["solid"], ring)
	}
	if coverage["ring_slash"] <= ring {
		t.Errorf("斜杠环(%d)必须比净环(%d)像素多（斜杠是加法）", coverage["ring_slash"], ring)
	}
	if coverage["lamp"] <= ring {
		t.Errorf("心点灯(%d)必须比净环(%d)像素多（心点是加法）", coverage["lamp"], ring)
	}
}

// 行为：空闲态（免认证/暂停/启动中）图标在 16px 托盘尺寸下肉眼可见——
// 判据：画布覆盖率 ≥ 25%（2026-11-08 实证：6px 小灰点 = 11% 覆盖率，
// 用户报告"啥都看不到"）。
func TestIdleIconVisibleAtTraySize(t *testing.T) {
	// 托盘 100% DPI 是 32px 帧缩到 16px；直接测 16px 几何覆盖率
	// （systray 的 LR_DEFAULTSIZE 不会选 ICO 里的 16px 帧）。
	img := icondraw.Draw(16, icondraw.ShapeLamp)
	n := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a > 0 {
				n++
			}
		}
	}
	total := b.Dx() * b.Dy()
	if coverage := n * 100 / total; coverage < 25 {
		t.Errorf("空闲态图标覆盖率 %d%% < 25%%，16px 托盘上不可见", coverage)
	}
	// 覆盖率单靠环带就能过；必须单独证明心点存在（中心不透明、同尺寸净环中心透明）。
	if a := img.NRGBAAt(8, 8).A; a < 200 {
		t.Errorf("16px 心点缺失：中心 alpha=%d", a)
	}
	if a := icondraw.Draw(16, icondraw.ShapeRing).NRGBAAt(8, 8).A; a != 0 {
		t.Errorf("16px 净环中心应透明，实际 alpha=%d", a)
	}
}

// 行为：四状态图标统一盾牌轮廓（品牌符号与状态编码的载体）：
// 顶部是平直实心边、底部收尖、左右下角无像素；与圆点/圆环可分。
func TestStateIconsAreShieldShaped(t *testing.T) {
	hasSolidPixel := func(img image.Image, x0, x1, y0, y1 int) bool {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if _, _, _, a := img.At(x, y).RGBA(); a > 50000 {
					return true
				}
			}
		}
		return false
	}
	hasPixel := func(img image.Image, x0, x1, y0, y1 int) bool {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if _, _, _, a := img.At(x, y).RGBA(); a > 0 {
					return true
				}
			}
		}
		return false
	}
	for _, shape := range []string{"solid", "ring", "ring_slash", "lamp"} {
		img := iconFrame(t, shape, 32)
		// 平顶：y=4 附近横跨中部应有实心像素（圆顶在此区只有低透明边缘）。
		if !hasSolidPixel(img, 9, 23, 4, 7) {
			t.Errorf("%s：顶部平边无实心像素，不是盾牌轮廓", shape)
		}
		// 底尖：中线底部有像素。
		if !hasPixel(img, 14, 18, 27, 32) {
			t.Errorf("%s：底部收尖缺失", shape)
		}
		// 左右下角收口：角区不得有像素。
		if hasPixel(img, 0, 3, 24, 32) {
			t.Errorf("%s：左下角有像素，盾牌底部未收口", shape)
		}
		if hasPixel(img, 29, 32, 24, 32) {
			t.Errorf("%s：右下角有像素，盾牌底部未收口", shape)
		}
	}
}

// 行为：256px 实心盾内部不得有半透明"发丝"（2026-12-12 版把圆角弧线
// 画进图形内部，产生 136 个内部低 alpha 像素；回归判据：内部异常=0）。
func TestShieldHasNoInteriorHairline(t *testing.T) {
	img := icondraw.Draw(256, icondraw.ShapeSolid)
	anomalies := 0
	b := img.Bounds()
	for y := 1; y < b.Max.Y-1; y++ {
		for x := 1; x < b.Max.X-1; x++ {
			a := img.NRGBAAt(x, y).A
			if a == 0 || a >= 200 {
				continue
			}
			// 上下左右 6px 外均为不透明 → 该低 alpha 像素在图形内部。
			opaqueAround := true
			for _, d := range [][2]int{{0, -6}, {0, 6}, {-6, 0}, {6, 0}} {
				nx, ny := x+d[0], y+d[1]
				if nx < 0 || ny < 0 || nx >= b.Max.X || ny >= b.Max.Y || img.NRGBAAt(nx, ny).A <= 250 {
					opaqueAround = false
					break
				}
			}
			if opaqueAround {
				anomalies++
			}
		}
	}
	if anomalies > 0 {
		t.Errorf("实心盾内部存在 %d 个半透明像素（圆角弧线画进图形内部的旧缺陷）", anomalies)
	}
}

// 行为：抗锯齿边缘必须保持状态色色相（NRGBA 非预乘；旧版把非预乘 RGB
// 写进 image.RGBA 预乘画布，边缘出现紫/黄毛边）。
func TestIconEdgeKeepsStateHue(t *testing.T) {
	img := iconFrame(t, "solid", 32)
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			n := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if n.A == 0 {
				continue
			}
			if n.R != 79 || n.G != 157 || n.B != 99 {
				t.Fatalf("(%d,%d) alpha=%d 颜色=%v，应为 #4f9d63（预乘混用会出彩色毛边）", x, y, n.A, n)
			}
		}
	}
}

// 行为：未知形状 → 明确报错（不静默退回实心）。
func TestIconShapeRejectsUnknown(t *testing.T) {
	if _, err := stateIconShape("#4f9d63", "star"); err == nil {
		t.Fatal("未知形状必须报错")
	}
}

// 行为：旧签名 stateIcon(色) 等价于 stateIconShape(色, "solid")（兼容存量测试）。
func TestLegacyStateIconIsSolid(t *testing.T) {
	a, err := stateIcon("#4f9d63")
	if err != nil {
		t.Fatal(err)
	}
	b, err := stateIconShape("#4f9d63", "solid")
	if err != nil {
		t.Fatal(err)
	}
	if !imageOpaquesEqual(a, b) {
		t.Error("stateIcon 应与 solid 形状逐字节一致")
	}
}

func imageOpaquesEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
