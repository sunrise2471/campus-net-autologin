package main

import (
	"bytes"
	"image"
	"image/png"
	"testing"
)

// 行为：品牌图标（exe 图标）多档尺寸统一盾牌轮廓，与托盘状态图标同几何
// 同源（盾牌几何只画一处，两处共用）。检测与 icon_shape_test 同判据：
// 顶部平边为实心区、底部收尖且两角收口；16px 档托盘缩放场景可见。

func TestBrandIconIsShieldShaped(t *testing.T) {
	decode := func(size int) image.Image {
		img, err := png.Decode(bytes.NewReader(brandPNG(size)))
		if err != nil {
			t.Fatalf("%dpx 解码失败: %v", size, err)
		}
		return img
	}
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
	coverage := func(img image.Image) int {
		n, total := 0, 0
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				total++
				if _, _, _, a := img.At(x, y).RGBA(); a > 0 {
					n++
				}
			}
		}
		return n * 100 / total
	}

	// 32px：完整盾牌特征（与托盘图标同判据）。
	img := decode(32)
	if !hasSolidPixel(img, 9, 23, 4, 7) {
		t.Error("32px：顶部平边无实心像素，不是盾牌轮廓")
	}
	if !hasPixel(img, 14, 18, 27, 32) {
		t.Error("32px：底部收尖缺失")
	}
	if hasPixel(img, 0, 3, 24, 32) || hasPixel(img, 29, 32, 24, 32) {
		t.Error("32px：底部两角有像素，盾牌未收口")
	}

	// 16px：托盘/任务栏缩放场景可见（判据同 TestIdleIconVisibleAtTraySize）。
	small := decode(16)
	if c := coverage(small); c < 25 {
		t.Errorf("16px：覆盖率 %d%% < 25%%，托盘上不可见", c)
	}

	// 48/256：可解码且轮廓有像素（非空、非满画布）。
	for _, size := range []int{48, 256} {
		big := decode(size)
		if c := coverage(big); c < 25 || c > 95 {
			t.Errorf("%dpx：覆盖率 %d%% 异常（盾牌应占画布大部分但留边）", size, c)
		}
	}
}
