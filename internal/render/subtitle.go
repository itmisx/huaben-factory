package render

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// LeadPad 是成片尾部补足的时长，与 pipeline 的格间缓冲对应。
const LeadPad = 0.35

// Style 是字幕样式，对应应用设置里的可配项。
type Style struct {
	Width       int // 画面宽度；条带与画面等宽以便 overlay 时 x=0
	StripH      int // 条带高度
	FontSize    float64
	LineChars   int // 单行上限字数
	MaxLines    int
	Outline     int // 描边粗细（像素）
	FillColor   color.RGBA
	StrokeColor color.RGBA
}

func DefaultStyle(width int) Style {
	return Style{
		Width: width, StripH: 220, FontSize: 36, LineChars: 18, MaxLines: 2, Outline: 3,
		FillColor:   color.RGBA{255, 255, 255, 255},
		StrokeColor: color.RGBA{16, 19, 25, 235},
	}
}

// Renderer 复用已加载的字体与字形缓存。
type Renderer struct {
	mu   sync.Mutex
	font *sfnt.Font
	path string
	face font.Face
	size float64
}

func NewRenderer() (*Renderer, error) {
	f, p, err := loadFont()
	if err != nil {
		return nil, err
	}
	return &Renderer{font: f, path: p}, nil
}

// FontPath 返回实际使用的字体，供日志与排查。
func (r *Renderer) FontPath() string { return r.path }

func (r *Renderer) faceFor(size float64) (font.Face, error) {
	if r.face != nil && r.size == size {
		return r.face, nil
	}
	fa, err := newFace(r.font, size)
	if err != nil {
		return nil, err
	}
	r.face, r.size = fa, size
	return fa, nil
}

// Strip 渲染一条字幕为透明底 PNG，返回写入的路径。
// 只渲染字幕条带而非整帧：整帧 PNG 在 12 格 × 每格数句的规模下既占内存又拖慢编码。
func (r *Renderer) Strip(text, outPath string, st Style) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	fa, err := r.faceFor(st.FontSize)
	if err != nil {
		return err
	}
	lines := wrap(text, st.LineChars, st.MaxLines)

	img := image.NewRGBA(image.Rect(0, 0, st.Width, st.StripH))
	// 透明底：overlay 时只有文字压在画面上
	draw.Draw(img, img.Bounds(), image.Transparent, image.Point{}, draw.Src)

	lineH := int(st.FontSize * 1.5)
	totalH := lineH * len(lines)
	y0 := (st.StripH-totalH)/2 + int(st.FontSize)

	for i, ln := range lines {
		w := textWidth(fa, ln)
		x := (st.Width - w) / 2
		y := y0 + i*lineH
		// 描边：同一字符按八方向偏移画深色，再在中心画白色
		for dx := -st.Outline; dx <= st.Outline; dx++ {
			for dy := -st.Outline; dy <= st.Outline; dy++ {
				if dx == 0 && dy == 0 {
					continue
				}
				drawText(img, fa, ln, x+dx, y+dy, st.StrokeColor)
			}
		}
		drawText(img, fa, ln, x, y, st.FillColor)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

func drawText(dst *image.RGBA, fa font.Face, s string, x, y int, c color.RGBA) {
	d := &font.Drawer{
		Dst: dst, Src: image.NewUniform(c), Face: fa,
		Dot: fixed.P(x, y),
	}
	d.DrawString(s)
}

func textWidth(fa font.Face, s string) int {
	return font.MeasureString(fa, s).Round()
}

// wrap 按标点折行，超出 maxLines 时截断并加省略号。
// 中文没有词边界，只能靠标点与字数——这也是设计稿里定的规则（单行 ≤18 字，最多 2 行）。
func wrap(text string, perLine, maxLines int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	breakAfter := "，。！？；：、"
	var lines []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			lines = append(lines, string(cur))
			cur = nil
		}
	}
	for _, ch := range text {
		cur = append(cur, ch)
		if len(cur) >= perLine {
			flush()
			continue
		}
		if strings.ContainsRune(breakAfter, ch) && len(cur) >= perLine*2/3 {
			flush()
		}
	}
	flush()

	if len(lines) > maxLines {
		lines = lines[:maxLines]
		last := []rune(lines[maxLines-1])
		if utf8.RuneCountInString(lines[maxLines-1]) > perLine-1 {
			last = last[:perLine-1]
		}
		lines[maxLines-1] = string(last) + "…"
	}
	return lines
}
