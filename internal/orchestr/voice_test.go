package orchestr

import (
	"testing"

	"huaben-factory/internal/model"
	ttsprov "huaben-factory/internal/provider/tts"
)

const narratorVoice = "zh_female_shaoergushi_uranus_bigtts"

func chars(cs ...model.Character) *model.Storyboard {
	return &model.Storyboard{Characters: cs}
}

// 同一片里的角色必须听得出区别，也不能和旁白同声。
// 这比「每个角色都拿到最优解」更要紧——两个角色同声，观众分不清谁在说话。
func TestAssignVoices_角色之间不重复且避开旁白(t *testing.T) {
	sb := chars(
		model.Character{ID: "sun", Name: "小太阳", Gender: "男", Age: "儿童", Persona: "活泼 好奇"},
		model.Character{ID: "leaf", Name: "小叶子", Gender: "女", Age: "儿童", Persona: "稚嫩 可爱"},
		model.Character{ID: "prof", Name: "教授", Gender: "男", Age: "中年", Persona: "渊博 沉稳"},
	)
	assignVoices(sb, narratorVoice)

	seen := map[string]string{narratorVoice: "旁白"}
	for _, c := range sb.Characters {
		if c.VoiceID == "" {
			t.Errorf("角色 %s 没分到音色", c.ID)
			continue
		}
		if who, dup := seen[c.VoiceID]; dup {
			t.Errorf("角色 %s 与 %s 用了同一把音色 %s", c.ID, who, c.VoiceID)
		}
		seen[c.VoiceID] = c.ID
	}
}

// 性别是硬约束：性别错了，其余再贴切也不能用。
func TestAssignVoices_性别匹配(t *testing.T) {
	sb := chars(
		model.Character{ID: "a", Gender: "女", Age: "青年", Persona: "开朗"},
		model.Character{ID: "b", Gender: "男", Age: "中年", Persona: "沉稳"},
	)
	assignVoices(sb, narratorVoice)

	byID := map[string]ttsprov.VoiceInfo{}
	for _, v := range ttsprov.Catalog() {
		byID[v.ID] = v
	}
	for _, c := range sb.Characters {
		v, ok := byID[c.VoiceID]
		if !ok {
			t.Fatalf("角色 %s 分到了目录外的音色 %s", c.ID, c.VoiceID)
		}
		if v.Gender != c.Gender {
			t.Errorf("角色 %s 期望 %s 声，实得 %s（%s）", c.ID, c.Gender, v.Gender, v.Name)
		}
	}
}

// 已手动绑定的音色不得被自动覆盖——自动只做兜底。
func TestAssignVoices_不覆盖手动绑定(t *testing.T) {
	const manual = "zh_male_sunwukong_uranus_bigtts"
	sb := chars(
		model.Character{ID: "a", Gender: "男", VoiceID: manual},
		model.Character{ID: "b", Gender: "女"},
	)
	assignVoices(sb, narratorVoice)

	if sb.Characters[0].VoiceID != manual {
		t.Errorf("手动绑定被覆盖：%s", sb.Characters[0].VoiceID)
	}
	if sb.Characters[1].VoiceID == manual {
		t.Error("自动分配撞上了已手动占用的音色")
	}
}

// 结果必须稳定：同一份角色表反复分配应得到同一组音色，
// 否则每次重跑分镜，配音都得跟着全部重来。
func TestAssignVoices_结果稳定(t *testing.T) {
	mk := func() *model.Storyboard {
		return chars(
			model.Character{ID: "sun", Gender: "男", Age: "儿童", Persona: "活泼"},
			model.Character{ID: "leaf", Gender: "女", Age: "儿童", Persona: "稚嫩"},
		)
	}
	a, b := mk(), mk()
	assignVoices(a, narratorVoice)
	assignVoices(b, narratorVoice)
	for i := range a.Characters {
		if a.Characters[i].VoiceID != b.Characters[i].VoiceID {
			t.Errorf("角色 %s 两次分配结果不同：%s vs %s",
				a.Characters[i].ID, a.Characters[i].VoiceID, b.Characters[i].VoiceID)
		}
	}
}

// 缺线索时也要给出音色，不能留空——留空会退回默认音色，一片里的角色全同声。
func TestAssignVoices_无线索也不留空(t *testing.T) {
	sb := chars(
		model.Character{ID: "x", Name: "神秘人"},
		model.Character{ID: "y", Name: "路人"},
	)
	assignVoices(sb, narratorVoice)
	if sb.Characters[0].VoiceID == "" || sb.Characters[1].VoiceID == "" {
		t.Fatal("缺线索时未分配音色")
	}
	if sb.Characters[0].VoiceID == sb.Characters[1].VoiceID {
		t.Error("缺线索时两个角色分到了同一把音色")
	}
}

// 年龄必须压过气质。用例数据取自实机产出的一话，不是编的。
//
// 实测撞到过：「女/少年」的朵朵配到了「温柔妈妈」（女/中年）。她的气质是
// 「温柔 安静」，而「温柔妈妈」的标签里正好有「温柔」——整词命中。旧算法里
// 年龄只值 3 分、气质整词值 3 分，于是它与「邻家女孩」（女/少年）同为 13 分，
// 靠散列随机选中了中年那把。少年配中年的音色，听感差得比气质不合远得多，
// 故改为年龄同档 5 分、相邻 2 分、隔档 0 分，并给气质封顶。
func TestAssignVoices_年龄优先于气质(t *testing.T) {
	sb := chars(model.Character{
		ID: "duoduo", Name: "朵朵", Gender: "女", Age: "少年",
		Persona:      "温柔 安静",
		AppearanceCN: "小巧身材的卡通变色龙，圆眼睛周围有橙色花纹，短卷尾巴，身上带有橙色小圆点",
	})
	assignVoices(sb, narratorVoice)

	byID := map[string]ttsprov.VoiceInfo{}
	for _, v := range ttsprov.Catalog() {
		byID[v.ID] = v
	}
	got := byID[sb.Characters[0].VoiceID]
	if got.Age == "中年" || got.Age == "老年" {
		t.Errorf("少年角色配到了 %s 的音色「%s」", got.Age, got.Name)
	}
}

// 每个角色一把音色，且都不是旁白那把——这是「逐角色配音」的全部含义。
func TestAssignVoices_逐角色而非全篇一色(t *testing.T) {
	sb := chars(
		model.Character{ID: "a", Name: "甲", Gender: "男", Age: "儿童", Persona: "活泼"},
		model.Character{ID: "b", Name: "乙", Gender: "女", Age: "少年", Persona: "文静"},
		model.Character{ID: "c", Name: "丙", Gender: "男", Age: "中年", Persona: "沉稳"},
		model.Character{ID: "d", Name: "丁", Gender: "女", Age: "青年", Persona: "开朗"},
	)
	assignVoices(sb, narratorVoice)

	set := map[string]bool{}
	for _, c := range sb.Characters {
		if c.VoiceID == narratorVoice {
			t.Errorf("角色 %s 与旁白同声", c.Name)
		}
		if set[c.VoiceID] {
			t.Errorf("音色 %s 被多个角色共用", c.VoiceID)
		}
		set[c.VoiceID] = true
	}
	if len(set) != len(sb.Characters) {
		t.Errorf("%d 个角色只用到 %d 把音色", len(sb.Characters), len(set))
	}
}
