package tts

import "testing"

// 老年男性角色必须选到擎苍。
//
// 补它之前目录里「男/老年」是空的：蘑菇博士（男/老年/博学 和蔼 幽默）只能退到
// 中年的渊博小叔。补进来时还有个坑——擎苍在官方目录归「角色扮演」，若照搬把
// narrator 位标成 true，score 里 h.Narrat == v.Narrat 那 4 分就拿不到
// （角色匹配时 Hint.Narrat 恒为 false），13:11 又会被渊博小叔顶掉。
func TestPick_老年男性选擎苍(t *testing.T) {
	got := Pick(Hint{Gender: "男", Age: "老年", Persona: "博学 和蔼 幽默"}, map[string]bool{}, "mushroom")
	if got.Name != "擎苍" {
		t.Errorf("男/老年角色应选擎苍，实得 %s（%s/%s）", got.Name, got.Gender, got.Age)
	}
}

// 补了擎苍不该挤掉别的年龄段——它只补空档，不参与青年及以下的竞争。
//
// 这里刻意不断言「谁应该被选中」。以「男/青年/沉稳 警觉 耐力」为例，
// 渊博小叔（中年，沉稳整词命中 +3）、儒雅青年、活力小哥三者同为 16 分，
// 最终由散列裁决——那是任意结果，不是设计意图，钉它等于把缺陷固化成契约。
// 能断言的只有「擎苍不该出现在这些格里」。
func TestPick_擎苍不越位(t *testing.T) {
	for _, h := range []Hint{
		{Gender: "男", Age: "青年", Persona: "沉稳 警觉 耐力"},
		{Gender: "男", Age: "少年", Persona: "好奇 天真"},
		{Gender: "男", Age: "儿童", Persona: "活泼 好奇 直率"},
		{Gender: "女", Age: "青年", Persona: "勤劳 无私 勇敢"},
	} {
		if got := Pick(h, map[string]bool{}, h.Age+h.Persona); got.Name == "擎苍" {
			t.Errorf("%s/%s/%s 不该选到擎苍", h.Gender, h.Age, h.Persona)
		}
	}
}

// 近义气质必须分得出高下，不能靠散列裁决。
//
// 这条曾是「已知缺陷」记录：「男/青年/沉稳 警觉 耐力」下最高分 16 分并列 3 个
// （含年龄差一档的渊博小叔），选谁全看散列。原因是整词落空后退化成单字重合，
// 「活力」对「耐力」与「沉静」对「沉稳」同记 1 分。
//
// 换成显式近义词表、并对差两档的年龄真扣分之后，同一输入下最高分 19 分、
// 唯一。断言唯一性而不是断言「选中谁」——前者是设计意图，后者仍可能是巧合。
func TestPick_近义气质分得出高下(t *testing.T) {
	for _, h := range []Hint{
		{Gender: "男", Age: "青年", Persona: "沉稳 警觉 耐力"},
		{Gender: "女", Age: "儿童", Persona: "活泼 好奇 稚嫩"},
		{Gender: "男", Age: "儿童", Persona: "活泼 好奇 爱提问"},
	} {
		top, tied := -100, 0
		for _, v := range catalog {
			switch sc := score(v, h); {
			case sc > top:
				top, tied = sc, 1
			case sc == top:
				tied++
			}
		}
		if tied != 1 {
			t.Errorf("%s/%s/%s：最高分 %d 有 %d 个并列，仍要靠散列裁决",
				h.Gender, h.Age, h.Persona, top, tied)
		}
	}
}
