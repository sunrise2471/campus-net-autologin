// Package icondraw 盾牌图标几何绘制（品牌符号，单一出处）：
// 托盘状态图标（cmd/cnalw）与 exe 品牌图标（cmd/cnalw/genicon）共用，
// 保证两处同几何同源。输出为 alpha 掩码（1px 边缘抗锯齿），颜色由调用方
// 按各自词表着色（托盘色值来自 internal/api，品牌色为 accent 常量）。
package icondraw

import (
	"image"
	"image/color"
	"math"
)

// Shape 盾牌内部的状态编码（§13.2：颜色不得是唯一载体）。
type Shape string

const (
	ShapeSolid     Shape = "solid"      // 实心盾（在线/品牌图标）
	ShapeRing      Shape = "ring"       // 盾环（离线/门户不可达）
	ShapeRingSlash Shape = "ring_slash" // 盾环+斜杠（登录被拒）
	ShapeLamp      Shape = "lamp"       // 盾环+心点（免认证/暂停/启动中）
)

// ringScale 环带内轮廓相对外轮廓的相似缩放（1=外轮廓）。相似缩放保持
// 形状，环带在各边等宽；0.67 对应环带宽约 4px（等效半径 12.2 的盾牌）。
const ringScale = 0.67

// Draw 在 size×size 画布上绘制盾牌掩码（A 通道为覆盖率，RGB 未用）。
// 几何以 32px 为基准等比缩放：16px 下尖顶与环带同步变细，256px 下同比例。
func Draw(size int, shape Shape) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	k := float64(size) / 32
	shieldVerts := func(scale float64) [][2]float64 {
		cx, cy := 16.0, 16.0
		outer := [][2]float64{
			{16, 2}, {28, 6}, {28, 18}, {22, 29},
			{16, 30}, {10, 29}, {2, 18}, {2, 6},
		}
		verts := make([][2]float64, len(outer))
		for i, v := range outer {
			verts[i] = [2]float64{(cx + (v[0]-cx)*scale) * k, (cy + (v[1]-cy)*scale) * k}
		}
		return verts
	}
	shieldDist := func(px, py, scale float64) float64 {
		verts := shieldVerts(scale)
		d := math.Inf(1)
		for i := range verts {
			a, b := verts[i], verts[(i+1)%len(verts)]
			if dd := segDist(px, py, a[0], a[1], b[0], b[1]); dd < d {
				d = dd
			}
		}
		if pointInPoly(px, py, verts) {
			return -d
		}
		return d
	}
	// 环带 = 外轮廓内且内轮廓外（双距离场乘积；uint8 相乘会溢出截断，
	// 必须转 int 再除）。
	ring := func(px, py float64) uint8 {
		return uint8(int(sdAlpha(shieldDist(px, py, 1)))*int(sdAlpha(-shieldDist(px, py, ringScale)))/255)
	}
	var draw func(x, y float64) uint8
	switch shape {
	case ShapeSolid:
		draw = func(x, y float64) uint8 { return sdAlpha(shieldDist(x, y, 1)) }
	case ShapeLamp:
		// 心点在盾牌内孔中心，16px 托盘缩放后仍可辨
		// （判据见 TestIdleIconVisibleAtTraySize）。
		draw = func(x, y float64) uint8 {
			dot := sdAlpha(math.Sqrt((x-16*k)*(x-16*k)+(y-16*k)*(y-16*k)) - 6*k)
			if dot > ring(x, y) {
				return dot
			}
			return ring(x, y)
		}
	case ShapeRing:
		draw = ring
	case ShapeRingSlash:
		// 斜杠线段（左下到右上），线宽 1.2k，叠加在环带上。
		draw = func(x, y float64) uint8 {
			slash := sdAlpha(segDist(x, y, 8*k, 24*k, 24*k, 8*k) - 1.2*k)
			if slash > ring(x, y) {
				return slash
			}
			return ring(x, y)
		}
	default:
		return img // 未知形状：空掩码（调用方经 stateIconShape 报错，此处防御）
	}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if a := draw(float64(x)+0.5, float64(y)+0.5); a > 0 {
				img.SetRGBA(x, y, color.RGBA{A: a})
			}
		}
	}
	return img
}

// segDist 点到线段 (x1,y1)-(x2,y2) 的最短距离。
func segDist(px, py, x1, y1, x2, y2 float64) float64 {
	dx, dy := x2-x1, y2-y1
	l2 := dx*dx + dy*dy
	t := ((px-x1)*dx + (py-y1)*dy) / l2
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	ox, oy := px-(x1+t*dx), py-(y1+t*dy)
	return math.Sqrt(ox*ox + oy*oy)
}

// pointInPoly 射线法判断点是否在多边形内。
func pointInPoly(px, py float64, verts [][2]float64) bool {
	inside := false
	n := len(verts)
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		xi, yi := verts[i][0], verts[i][1]
		xj, yj := verts[j][0], verts[j][1]
		if (yi > py) != (yj > py) && px < (xj-xi)*(py-yi)/(yj-yi)+xi {
			inside = !inside
		}
	}
	return inside
}

// sdAlpha 有符号距离→覆盖率：1px 边缘渐变。
func sdAlpha(d float64) uint8 {
	a := 0.5 - d
	switch {
	case a <= 0:
		return 0
	case a >= 1:
		return 255
	default:
		return uint8(a * 255)
	}
}
