// Package render 负责字幕位图渲染。
//
// 为什么不交给 ffmpeg：系统 ffmpeg 的编译选项不可控，libass / drawtext 未必启用
// （PRD 决策 D4 只要求 ffmpeg 存在，不能假设它带哪些组件）。
// 自己画成 PNG 叠加层，字幕效果与 ffmpeg 的构建方式彻底解耦。
package render

import (
	"os"
	"runtime"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
)

// candidates 按优先级列出系统中文字体。
// 优先纯 TTF（解析简单），其次 TTC（字体集合，取第 0 个）。
func candidates() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{
			"/Library/Fonts/Arial Unicode.ttf",
			"/System/Library/Fonts/Supplemental/Arial Unicode.ttf",
			"/System/Library/Fonts/Hiragino Sans GB.ttc",
			"/System/Library/Fonts/STHeiti Medium.ttc",
			"/System/Library/Fonts/Supplemental/Songti.ttc",
		}
	case "windows":
		return []string{
			`C:\Windows\Fonts\msyh.ttc`, // 微软雅黑
			`C:\Windows\Fonts\msyh.ttf`,
			`C:\Windows\Fonts\simhei.ttf`, // 黑体
			`C:\Windows\Fonts\simsun.ttc`,
		}
	default:
		return []string{
			"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/truetype/noto/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
		}
	}
}

// loadFont 找到第一个可用的中文字体。
// 返回的 error 里带上尝试过的路径，便于用户排查。
func loadFont() (*sfnt.Font, string, error) {
	var tried []string
	for _, p := range candidates() {
		data, err := os.ReadFile(p)
		if err != nil {
			tried = append(tried, p)
			continue
		}
		// .ttc 是字体集合，Parse 会失败，需走 ParseCollection
		if f, err := sfnt.Parse(data); err == nil {
			return f, p, nil
		}
		if coll, err := sfnt.ParseCollection(data); err == nil && coll.NumFonts() > 0 {
			if f, err := coll.Font(0); err == nil {
				return f, p, nil
			}
		}
		tried = append(tried, p)
	}
	return nil, "", &FontError{Tried: tried}
}

type FontError struct{ Tried []string }

func (e *FontError) Error() string {
	return "未找到可用的中文字体，已尝试：" + joinPaths(e.Tried)
}

func joinPaths(ps []string) string {
	s := ""
	for i, p := range ps {
		if i > 0 {
			s += "、"
		}
		s += p
	}
	return s
}

func newFace(f *sfnt.Font, size float64) (font.Face, error) {
	return opentype.NewFace(f, &opentype.FaceOptions{
		Size: size, DPI: 72, Hinting: font.HintingFull,
	})
}
