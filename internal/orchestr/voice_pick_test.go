package orchestr

import (
	"context"
	"errors"
	"testing"

	"huaben-factory/internal/model"
	textprov "huaben-factory/internal/provider/text"
	ttsprov "huaben-factory/internal/provider/tts"
)

// pickerText 是只关心 SelectVoices 的编剧桩。
type pickerText struct {
	textprov.Provider
	picks map[string]string
	err   error
	calls int
}

func (p *pickerText) ID() string { return "picker" }
func (p *pickerText) SelectVoices(context.Context, []model.Character, []textprov.VoiceOption) (map[string]string, error) {
	p.calls++
	return p.picks, p.err
}

func castOf(sb *model.Storyboard) map[string]string {
	out := map[string]string{}
	for _, c := range sb.Characters {
		out[c.ID] = c.VoiceID
	}
	return out
}

func threeChars() *model.Storyboard {
	return &model.Storyboard{Characters: []model.Character{
		{ID: "a", Name: "阿骏", Gender: "男", Age: "青年", Persona: "沉稳 警觉 耐力"},
		{ID: "b", Name: "小蜜", Gender: "女", Age: "青年", Persona: "勤劳 无私 勇敢"},
		{ID: "c", Name: "博士", Gender: "男", Age: "老年", Persona: "博学 和蔼"},
	}}
}

func runnerWithText(t *testing.T, tp textprov.Provider) *Runner {
	t.Helper()
	_, r, _ := setup(t)
	prov := *r.providers()
	prov.Text = tp
	r.SetProviders(prov)
	return r
}

// 模型给的合法选择应当被采纳。
func TestAssignVoicesWithModel_采纳合法选择(t *testing.T) {
	sb := threeChars()
	tp := &pickerText{picks: map[string]string{
		"a": "zh_male_ruyaqingnian_uranus_bigtts",
		"b": "zh_female_kailangjiejie_uranus_bigtts",
		"c": "zh_male_qingcang_uranus_bigtts",
	}}
	runnerWithText(t, tp).assignVoicesWithModel(context.Background(), sb, "")

	got := castOf(sb)
	for id, want := range tp.picks {
		if got[id] != want {
			t.Errorf("角色 %s 的音色 = %q，期望 %q", id, got[id], want)
		}
	}
}

// 模型一定会编 ID。编出来的必须当场丢掉，退回本地匹配——
// 否则要等到配音那步由服务端报「音色不存在」，那时整格已经白跑。
func TestAssignVoicesWithModel_编造的ID被丢弃(t *testing.T) {
	sb := threeChars()
	tp := &pickerText{picks: map[string]string{
		"a": "zh_male_wenrou_bigtts", // 不存在
		"b": "zh_female_kailangjiejie_uranus_bigtts",
	}}
	runnerWithText(t, tp).assignVoicesWithModel(context.Background(), sb, "")

	got := castOf(sb)
	if got["a"] == "zh_male_wenrou_bigtts" {
		t.Error("编造的音色 ID 不该被采纳")
	}
	if got["a"] == "" || !ttsprov.Known(got["a"]) {
		t.Errorf("被丢弃后应由本地匹配补上一个真实音色，实得 %q", got["a"])
	}
	if got["b"] != "zh_female_kailangjiejie_uranus_bigtts" {
		t.Errorf("同一批里合法的那条应当保留，实得 %q", got["b"])
	}
}

// 两个角色同声，观众分不清谁在说话——重复必须拦下。
func TestAssignVoicesWithModel_重复音色被拦下(t *testing.T) {
	sb := threeChars()
	same := "zh_male_ruyaqingnian_uranus_bigtts"
	tp := &pickerText{picks: map[string]string{"a": same, "c": same}}
	runnerWithText(t, tp).assignVoicesWithModel(context.Background(), sb, "")

	got := castOf(sb)
	if got["a"] == got["c"] {
		t.Errorf("两个角色拿到同一把音色：%q", got["a"])
	}
}

// 角色与旁白同声同样分不清，且旁白那把由配置指定，不在候选之列。
func TestAssignVoicesWithModel_不得撞旁白(t *testing.T) {
	sb := threeChars()
	narr := "zh_male_cixingjieshuonan_uranus_bigtts"
	tp := &pickerText{picks: map[string]string{"a": narr}}
	runnerWithText(t, tp).assignVoicesWithModel(context.Background(), sb, narr)

	if got := castOf(sb); got["a"] == narr {
		t.Error("角色不该拿到旁白占用的那把音色")
	}
}

// 模型这一路整个失败时，流程必须照常走完——它只是锦上添花。
func TestAssignVoicesWithModel_失败时全部退回本地(t *testing.T) {
	sb := threeChars()
	tp := &pickerText{err: errors.New("网络不通")}
	runnerWithText(t, tp).assignVoicesWithModel(context.Background(), sb, "")

	for id, v := range castOf(sb) {
		if v == "" || !ttsprov.Known(v) {
			t.Errorf("角色 %s 应由本地匹配给出真实音色，实得 %q", id, v)
		}
	}
}

// 角色已有音色（用户手动选过）时，不该再去问模型，更不该被覆盖。
func TestAssignVoicesWithModel_已有音色不问也不改(t *testing.T) {
	sb := threeChars()
	fixed := "zh_male_gaolengchenwen_uranus_bigtts"
	for i := range sb.Characters {
		sb.Characters[i].VoiceID = fixed
	}
	tp := &pickerText{picks: map[string]string{"a": "zh_male_qingcang_uranus_bigtts"}}
	runnerWithText(t, tp).assignVoicesWithModel(context.Background(), sb, "")

	if tp.calls != 0 {
		t.Errorf("全部角色都已有音色时不该调用模型，实际调用 %d 次", tp.calls)
	}
	for id, v := range castOf(sb) {
		if v != fixed {
			t.Errorf("角色 %s 的既有音色被改成了 %q", id, v)
		}
	}
}
