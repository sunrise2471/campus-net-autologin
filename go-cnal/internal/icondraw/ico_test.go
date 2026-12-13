package icondraw

import (
	"encoding/binary"
	"testing"
)

// ICO 容器是 Windows 侧唯一入口，坏帧不会在 Go 里报错，只会在托盘上变空白。
// 这里守编码/解码的边界：256 编码为 0、缺帧/截断/坏偏移必须报错。

func TestEncodeDecodeICORoundTrip(t *testing.T) {
	frames := []Frame{
		{Size: 32, PNG: []byte("png-32")},
		{Size: 256, PNG: []byte("png-256")},
	}
	ico, err := EncodeICO(frames)
	if err != nil {
		t.Fatal(err)
	}
	if n := int(binary.LittleEndian.Uint16(ico[4:])); n != 2 {
		t.Fatalf("帧数=%d，期望 2", n)
	}
	// 256 在 ICONDIRENTRY 里编码为 0（第二项偏移 6+16）。
	if w := ico[6+16]; w != 0 {
		t.Errorf("256px 目录宽字段应为 0，实际 %d", w)
	}
	for _, f := range frames {
		got, err := DecodeICOFrame(ico, f.Size)
		if err != nil {
			t.Fatalf("%dpx 取帧失败: %v", f.Size, err)
		}
		if string(got) != string(f.PNG) {
			t.Errorf("%dpx 帧内容不符: %q", f.Size, got)
		}
	}
	if _, err := DecodeICOFrame(ico, 48); err == nil {
		t.Error("缺 48px 帧必须报错")
	}
}

func TestEncodeICORejectsBadFrames(t *testing.T) {
	if _, err := EncodeICO(nil); err == nil {
		t.Error("空帧列表必须报错")
	}
	if _, err := EncodeICO([]Frame{{Size: 0, PNG: []byte("x")}}); err == nil {
		t.Error("0px 帧必须报错")
	}
	if _, err := EncodeICO([]Frame{{Size: 257, PNG: []byte("x")}}); err == nil {
		t.Error("257px 帧必须报错")
	}
}

func TestDecodeICOFrameRejectsBrokenInput(t *testing.T) {
	valid, err := EncodeICO([]Frame{{Size: 32, PNG: []byte("png-32")}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeICOFrame([]byte{0, 0, 1}, 32); err == nil {
		t.Error("截断头必须报错")
	}
	// 截断目录：头说 1 帧，但目录不足 16 字节。
	trunc := append([]byte{}, valid[:6]...)
	trunc = append(trunc, 0, 0)
	if _, err := DecodeICOFrame(trunc, 32); err == nil {
		t.Error("截断目录必须报错")
	}
	// 坏偏移：把第一帧 offset 指到文件外。
	bad := append([]byte{}, valid...)
	binary.LittleEndian.PutUint32(bad[6+12:], 0xFFFF)
	if _, err := DecodeICOFrame(bad, 32); err == nil {
		t.Error("坏偏移必须报错")
	}
}
