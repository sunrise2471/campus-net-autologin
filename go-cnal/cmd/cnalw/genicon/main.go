package main

// exe 图标生成（构建机工具，不随产品发布）：
//
//	go run ./cmd/cnalw/genicon     # 产出 cmd/cnalw/app.ico
//	rsrc -ico cmd/cnalw/app.ico -arch amd64 -o cmd/cnalw/rsrc_windows_amd64.syso
//
// 图标与托盘状态图标同一绘制法（盾牌品牌符号，内部/icondraw 同源）：
// ICO 里放 16/20/24/32/40/48/64/96/256 九档，覆盖资源管理器各视图与
// 任务栏/标题栏/开始菜单。syso 随构建自动链接进 exe。
// 版本信息（FileDescription 等）由 rsrc -manifest 或 -version 单独补——
// 当前只有图标，资源管理器列表里显示文件名即可（de-slop：不造无关元数据）。

import (
	"bytes"
	"image/color"
	"image/png"
	"os"

	"cnal/internal/icondraw"
)

func main() {
	sizes := []int{16, 20, 24, 32, 40, 48, 64, 96, 256}
	frames := make([]icondraw.Frame, 0, len(sizes))
	for _, size := range sizes {
		frames = append(frames, icondraw.Frame{Size: size, PNG: brandPNG(size)})
	}
	ico, err := icondraw.EncodeICO(frames)
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile("cmd/cnalw/app.ico", ico, 0o644); err != nil {
		panic(err)
	}
}

// brandPNG 指定尺寸的品牌盾牌 PNG（掩码着色为 accent 绿）。NRGBA 非预乘，
// 抗锯齿边缘不会出现预乘/非预乘混用导致的彩色毛边。
func brandPNG(size int) []byte {
	img := icondraw.Draw(size, icondraw.ShapeSolid)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if a := img.NRGBAAt(x, y).A; a > 0 {
				img.SetNRGBA(x, y, color.NRGBA{R: 79, G: 157, B: 99, A: a})
			}
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}
