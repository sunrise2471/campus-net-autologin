package main

import (
	"bytes"
	"encoding/binary"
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

// iconSize 图标边长（像素）。
const iconSize = 32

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
	img := icondraw.Draw(iconSize, icondraw.Shape(shape))
	// 掩码着色：A 通道保留几何覆盖率，RGB 换状态色。
	for y := 0; y < iconSize; y++ {
		for x := 0; x < iconSize; x++ {
			if a := img.RGBAAt(x, y).A; a > 0 {
				img.SetRGBA(x, y, color.RGBA{R: c.R, G: c.G, B: c.B, A: a})
			}
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		return nil, err
	}
	return wrapIco(pngBuf.Bytes(), iconSize)
}

// errUnknownShape 未知形状（调用方决定是否致命）。
var errUnknownShape = fmt.Errorf("未知图标形状")

// wrapIco 把单帧 PNG 封进 ICO 容器（ICONDIR + ICONDIRENTRY + PNG）。
func wrapIco(pngData []byte, size int) ([]byte, error) {
	if size <= 0 || size > 255 {
		return nil, fmt.Errorf("图标尺寸必须 1-255: %d", size)
	}
	var buf bytes.Buffer
	hdr := make([]byte, 6)
	binary.LittleEndian.PutUint16(hdr[2:], 1) // type=icon
	binary.LittleEndian.PutUint16(hdr[4:], 1) // count=1
	buf.Write(hdr)
	entry := make([]byte, 16)
	entry[0] = byte(size)
	entry[1] = byte(size)
	binary.LittleEndian.PutUint16(entry[4:], 1)  // planes
	binary.LittleEndian.PutUint16(entry[6:], 32) // bpp
	binary.LittleEndian.PutUint32(entry[8:], uint32(len(pngData)))
	binary.LittleEndian.PutUint32(entry[12:], 22) // offset
	buf.Write(entry)
	buf.Write(pngData)
	return buf.Bytes(), nil
}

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
