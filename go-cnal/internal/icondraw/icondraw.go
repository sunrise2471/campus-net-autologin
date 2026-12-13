// Package icondraw 盾牌图标几何绘制（品牌符号，单一出处）：
// 托盘状态图标（cmd/cnalw）与 exe 品牌图标（cmd/cnalw/genicon）共用，
// 保证两处同几何同源。输出为 alpha 掩码（1px 边缘抗锯齿），颜色由调用方
// 按各自词表着色（托盘色值来自 internal/api，品牌色为 accent 常量）。
//
// 2026-12-13 重做：盾形改为平顶、圆角肩、收尖底的正统盾牌（三次贝塞尔
// 采样成密折线，SDF 求距离）——替换 2026-12-12 的八边形+顶点圆弧，
// 那版把圆角弧线画进了图形内部（256px 可见 136 个内部半透明像素，
// 小尺寸边缘发虚）；着色改用 NRGBA，不再把非预乘 RGB 写进预乘画布，
// 消除抗锯齿边缘的紫/黄毛边。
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

// ringScale 环带内轮廓相对外轮廓的相似缩放（1=外轮廓）。
// 盾形顶边/侧边到中心均为 12/32，等比缩放即近似等宽环带：
// 0.75 对应 32px 下 3px、16px 下 1.5px 的环带（与面板 SVG 3px 描边对齐）。
const ringScale = 0.75

// Draw 在 size×size 画布上绘制盾牌掩码（A 通道为覆盖率，RGB 为 0）。
// 几何以 32px 为基准等比缩放。
func Draw(size int, shape Shape) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	k := float64(size) / 32
	outer := shieldPoints(k)
	inner := scaledPoints(outer, 16*k, 16*k, ringScale)
	shieldDist := func(px, py float64, pts []point) float64 {
		d := math.Inf(1)
		for i := range pts {
			a, b := pts[i], pts[(i+1)%len(pts)]
			if dd := segDist(px, py, a.x, a.y, b.x, b.y); dd < d {
				d = dd
			}
		}
		if pointInPoly(px, py, pts) {
			return -d
		}
		return d
	}
	ring := func(px, py float64) uint8 {
		return uint8(int(sdAlpha(shieldDist(px, py, outer))) * int(sdAlpha(-shieldDist(px, py, inner))) / 255)
	}
	var draw func(x, y float64) uint8
	switch shape {
	case ShapeSolid:
		draw = func(x, y float64) uint8 { return sdAlpha(shieldDist(x, y, outer)) }
	case ShapeLamp:
		draw = func(x, y float64) uint8 {
			cx, cy := 16*k, 16*k
			r := math.Max(2.4, 5.2*k)
			dot := sdAlpha(math.Hypot(x-cx, y-cy) - r)
			if dot > ring(x, y) {
				return dot
			}
			return ring(x, y)
		}
	case ShapeRing:
		draw = ring
	case ShapeRingSlash:
		draw = func(x, y float64) uint8 {
			w := math.Max(0.8, 1.2*k)
			slash := sdAlpha(segDist(x, y, 9.2*k, 22.8*k, 22.8*k, 9.2*k) - w)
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
				img.SetNRGBA(x, y, color.NRGBA{A: a})
			}
		}
	}
	return img
}

// point 二维点（32px 基准坐标）。
type point struct{ x, y float64 }

// shieldPoints 盾牌轮廓采样点（32×32 基准）：
// 平顶 (6.5,4)→(25.5,4)，圆角肩，侧边直落到 y=14.5，
// 下半段双三次贝塞尔收至底尖 (16,30)。曲线每段采样 24 点，
// 保证 SDF 距离场光滑（不依赖顶点圆角近似）。
func shieldPoints(k float64) []point {
	c := [][4]point{
		{{x: 6.5, y: 4}, {x: 25.5, y: 4}, {x: 25.5, y: 4}, {x: 25.5, y: 4}}, // 占位：顶边直线单独加
		{{x: 25.5, y: 4}, {x: 27.2, y: 4}, {x: 28, y: 4.8}, {x: 28, y: 6.5}},
		{{x: 28, y: 6.5}, {x: 28, y: 14.5}, {x: 28, y: 14.5}, {x: 28, y: 14.5}}, // 占位：右侧直线
		{{x: 28, y: 14.5}, {x: 28, y: 21.2}, {x: 23.8, y: 26.4}, {x: 16, y: 30}},
		{{x: 16, y: 30}, {x: 8.2, y: 26.4}, {x: 4, y: 21.2}, {x: 4, y: 14.5}},
		{{x: 4, y: 14.5}, {x: 4, y: 14.5}, {x: 4, y: 14.5}, {x: 4, y: 6.5}}, // 占位：左侧直线
		{{x: 4, y: 6.5}, {x: 4, y: 4.8}, {x: 4.8, y: 4}, {x: 6.5, y: 4}},
	}
	pts := []point{{x: 6.5 * k, y: 4 * k}}
	line := func(a, b point) {
		pts = append(pts, point{x: b.x * k, y: b.y * k})
	}
	bez := func(p0, p1, p2, p3 point) {
		const n = 24
		for i := 1; i <= n; i++ {
			t := float64(i) / n
			u := 1 - t
			x := u*u*u*p0.x + 3*u*u*t*p1.x + 3*u*t*t*p2.x + t*t*t*p3.x
			y := u*u*u*p0.y + 3*u*u*t*p1.y + 3*u*t*t*p2.y + t*t*t*p3.y
			pts = append(pts, point{x: x * k, y: y * k})
		}
	}
	line(c[0][0], c[0][1])
	bez(c[1][0], c[1][1], c[1][2], c[1][3])
	line(c[2][0], c[2][3])
	bez(c[3][0], c[3][1], c[3][2], c[3][3])
	bez(c[4][0], c[4][1], c[4][2], c[4][3])
	line(c[5][0], c[5][3])
	bez(c[6][0], c[6][1], c[6][2], c[6][3])
	// 去掉相邻重复点（直线段与贝塞尔衔接处）。
	out := pts[:1]
	for _, p := range pts[1:] {
		if math.Hypot(p.x-out[len(out)-1].x, p.y-out[len(out)-1].y) > 1e-9 {
			out = append(out, p)
		}
	}
	return out
}

// scaledPoints 按 (cx,cy) 中心相似缩放。
func scaledPoints(pts []point, cx, cy, scale float64) []point {
	out := make([]point, len(pts))
	for i, p := range pts {
		out[i] = point{x: cx + (p.x-cx)*scale, y: cy + (p.y-cy)*scale}
	}
	return out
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
	return math.Hypot(ox, oy)
}

// pointInPoly 射线法判断点是否在多边形内。
func pointInPoly(px, py float64, verts []point) bool {
	inside := false
	n := len(verts)
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		xi, yi := verts[i].x, verts[i].y
		xj, yj := verts[j].x, verts[j].y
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
