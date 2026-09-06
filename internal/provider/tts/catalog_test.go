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

// 记录一个已知缺陷：气质相近但用词不同的候选会同分，最终由散列裁决。
//
// 「沉稳」对上儒雅青年的「沉静」只按单字重合记 1 分，与活力小哥的
// 「活力」对「耐力」同样是 1 分——两者语义天差地别，得分却一样；而年龄
// 错一档的渊博小叔反因「沉稳」整词命中排到并列第一。
//
// 这条测试不主张某个答案正确，只把「确实存在多方同分」这个事实钉住：
// 将来改成由模型选音色后，它应当失败——那时才说明分数不再是唯一依据。
func TestPick_近义气质会同分_已知缺陷(t *testing.T) {
	h := Hint{Gender: "男", Age: "青年", Persona: "沉稳 警觉 耐力"}
	used := map[string]bool{}
	top, tied := -1, 0
	for _, v := range catalog {
		if used[v.ID] {
			continue
		}
		switch s := score(v, h); {
		case s > top:
			top, tied = s, 1
		case s == top:
			tied++
		}
	}
	if tied < 2 {
		t.Errorf("预期存在并列第一（当前实现的已知缺陷），实得 %d 个", tied)
	}
	t.Logf("最高分 %d，并列 %d 个", top, tied)
}
