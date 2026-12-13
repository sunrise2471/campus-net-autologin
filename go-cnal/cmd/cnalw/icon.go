package main

import (
	"bytes"
	"fmt"
	"image/color"
	"image/png"
	"strconv"

	"cnal/internal/icondraw"
)

// 托盘图标：状态色盾牌 ICO，PNG-in-ICO 封装（Vista+ 支持），纯 stdlib——
// 托盘不引图像库。色值来自 internal/api 词表（与 Python 守护同源）。
// 盾牌为品牌符号：几何绘制在 internal/icondraw（与 exe 品牌图标同源），
// 此处只负责着色（状态色）与封装。内部状态编码见 icondraw.Shape。
//
// 多尺寸（2026-12-13）：systray 用 LoadImage(LR_DEFAULTSIZE) 按 SM_CXICON
// 选帧（100% DPI=32、125%=40、150%=48、200%=64、300%=96），再交给 shell
// 缩到托盘小图标。100% 下仍是 32→16 的系统缩放（库的限制，无法在 ICO 层
// 绕开），125%+ 才用原生帧；每档单独渲染避免旧的单帧硬缩。

// trayIconSizes 托盘 ICO 帧（systray 实际会选的 SM_CXICON 尺寸）。
var trayIconSizes = []int{32, 40, 48, 64, 96}

// stateIcon 生成状态色实心盾牌 ICO（旧签名，等价 solid 形状）。
func stateIcon(colorHex string) ([]byte, error) {
	return stateIconShape(colorHex, "solid")
}

// stateIconShape 按形状生成状态色盾牌 ICO（规格 §13.2：颜色不得是唯一载体）：
// solid=实心盾（在线）、ring=盾环（离线/门户不可达）、ring_slash=盾环+斜杠
// （登录被拒）、lamp=盾环+心点（免认证/暂停/启动中，Python 守护状态灯同款）。
func stateIconShape(colorHex, shape string) ([]byte, error) {
	c, err := parseHexColor(colorHex)
	if err != nil {
		return nil, err
	}
	switch icondraw.Shape(shape) {
	case icondraw.ShapeSolid, icondraw.ShapeRing, icondraw.ShapeRingSlash, icondraw.ShapeLamp:
	default:
		return nil, errUnknownShape
	}
	frames := make([]icondraw.Frame, 0, len(trayIconSizes))
	for _, size := range trayIconSizes {
		img := icondraw.Draw(size, icondraw.Shape(shape))
		for y := 0; y < size; y++ {
			for x := 0; x < size; x++ {
				if a := img.NRGBAAt(x, y).A; a > 0 {
					img.SetNRGBA(x, y, color.NRGBA{R: c.R, G: c.G, B: c.B, A: a})
				}
			}
		}
		var pngBuf bytes.Buffer
		if err := png.Encode(&pngBuf, img); err != nil {
			return nil, err
		}
		frames = append(frames, icondraw.Frame{Size: size, PNG: pngBuf.Bytes()})
	}
	return icondraw.EncodeICO(frames)
}

// errUnknownShape 未知形状（调用方决定是否致命）。
var errUnknownShape = fmt.Errorf("未知图标形状")

// parseHexColor 解析 #rrggbb。
func parseHexColor(s string) (color.RGBA, error) {
	if len(s) != 7 || s[0] != '#' {
		return color.RGBA{}, fmt.Errorf("色值必须是 #rrggbb: %q", s)
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return color.RGBA{}, fmt.Errorf("色值必须是 #rrggbb: %q", s)
	}
	return color.RGBA{
		R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255,
	}, nil
}
