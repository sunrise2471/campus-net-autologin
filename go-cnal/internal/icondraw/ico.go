package icondraw

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// Frame 一帧 ICO 图像（PNG-in-ICO；Vista+ 支持，Windows 10/11 全尺寸可用）。
type Frame struct {
	Size int
	PNG  []byte
}

// EncodeICO 把多帧 PNG 封进 ICO 容器（ICONDIR + N×ICONDIRENTRY + PNG）。
// 多尺寸是托盘清晰度的关键：Windows 按 DPI 选 16/20/24/32/40/48，
// 只给 32 一帧会让系统硬缩，边缘发糊（2026-12-13 审计实证）。
func EncodeICO(frames []Frame) ([]byte, error) {
	if len(frames) == 0 {
		return nil, fmt.Errorf("ICO 至少一帧")
	}
	if len(frames) > 0xffff {
		return nil, fmt.Errorf("ICO 帧数超限: %d", len(frames))
	}
	var buf bytes.Buffer
	hdr := make([]byte, 6)
	binary.LittleEndian.PutUint16(hdr[2:], 1)                   // type=icon
	binary.LittleEndian.PutUint16(hdr[4:], uint16(len(frames))) // count
	buf.Write(hdr)
	offset := 6 + 16*len(frames)
	entries := make([]byte, 16*len(frames))
	for i, f := range frames {
		if f.Size <= 0 || f.Size > 256 {
			return nil, fmt.Errorf("图标尺寸必须 1-256: %d", f.Size)
		}
		e := entries[i*16:]
		if f.Size < 256 {
			e[0] = byte(f.Size)
			e[1] = byte(f.Size)
		} // 256 在 ICO 目录里编码为 0
		binary.LittleEndian.PutUint16(e[4:], 1)  // planes
		binary.LittleEndian.PutUint16(e[6:], 32) // bpp
		binary.LittleEndian.PutUint32(e[8:], uint32(len(f.PNG)))
		binary.LittleEndian.PutUint32(e[12:], uint32(offset))
		offset += len(f.PNG)
	}
	buf.Write(entries)
	for _, f := range frames {
		buf.Write(f.PNG)
	}
	return buf.Bytes(), nil
}

// DecodeICOFrame 从 ICO 容器取指定尺寸帧的 PNG 段（测试/可视导出共用）。
func DecodeICOFrame(ico []byte, size int) ([]byte, error) {
	if len(ico) < 6 || ico[2] != 1 || ico[3] != 0 {
		return nil, fmt.Errorf("不是 ICO")
	}
	n := int(binary.LittleEndian.Uint16(ico[4:]))
	for i := 0; i < n; i++ {
		off := 6 + i*16
		if off+16 > len(ico) {
			return nil, fmt.Errorf("ICO 目录截断")
		}
		e := ico[off : off+16]
		w := int(e[0])
		if w == 0 {
			w = 256
		}
		if w != size {
			continue
		}
		start := int(binary.LittleEndian.Uint32(e[12:]))
		end := start + int(binary.LittleEndian.Uint32(e[8:]))
		if start < 0 || end > len(ico) || start > end {
			return nil, fmt.Errorf("ICO 帧偏移非法")
		}
		return ico[start:end], nil
	}
	return nil, fmt.Errorf("ICO 无 %dpx 帧", size)
}
