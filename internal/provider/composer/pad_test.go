package composer

import (
	"testing"

	"huaben-factory/internal/model"
)

func storyWithStyle(style string) *model.Story {
	return &model.Story{Storyboard: &model.Storyboard{Style: style}}
}

// 补边颜色必须跟着画风走。
//
// 全彩档存在的理由就是「白底在手机端会让平台叠的点赞、评论图标看不清」；
// 若补边仍是白色，分镜宽高与成片宽高一不一致，画面周围就会重新出现两道白杠，
// 手机端的图标恰好落在那里——这一档的意义被补边抵消掉了。
func TestPadColor_全彩补黑白板补白(t *testing.T) {
	cases := []struct {
		name  string
		story *model.Story
		want  string
	}{
		{"全彩", storyWithStyle(model.StyleFull), "black"},
		{"白板淡彩", storyWithStyle(model.StyleColor), "white"},
		{"白板黑白", storyWithStyle(model.StyleMono), "white"},
		// 兜底路径：旧故事、异常数据都不该让合成崩掉
		{"未知风格", storyWithStyle("something-else"), "white"},
		{"故事板为空", &model.Story{}, "white"},
		{"故事为空", nil, "white"},
	}
	for _, c := range cases {
		if got := padColor(c.story); got != c.want {
			t.Errorf("%s：padColor = %q，期望 %q", c.name, got, c.want)
		}
	}
}
