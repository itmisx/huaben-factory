package tts

import "testing"

// 取自用户 8 个真实故事的 12 个角色。期望值是人工判定的「该选哪把」，
// 用来衡量本地匹配到底准到什么程度——不是猜的，是对着真实产出定的。
//
// 同一故事内的角色列在同一组，组内不得重音（used 会累积）。
var realCast = []struct {
	story string
	chars []struct{ id, gender, age, persona, want string }
}{
	{"为什么小孩子不能打", []struct{ id, gender, age, persona, want string }{
		{"qianqian", "女", "儿童", "活泼 好奇 黏人", "萌丫头"},
		{"mama", "女", "青年", "耐心有限 爱孩子 会自省", "温柔妈妈"},
	}},
	{"熊猫为什么有黑白颜色", []struct{ id, gender, age, persona, want string }{
		{"xiaomo", "男", "少年", "好奇 天真 有点臭美", "少年梓辛"},
	}},
	{"水晶为什么是透明的", []struct{ id, gender, age, persona, want string }{
		{"xiaowen", "男", "儿童", "活泼 好奇 爱提问", "天才童声"},
		{"xiaojing", "女", "少年", "温柔 澄澈 耐心", "邻家女孩"},
	}},
	{"蜜蜂蜇人后为什么会死", []struct{ id, gender, age, persona, want string }{
		{"xiaomi", "女", "青年", "勤劳 无私 勇敢", "开朗姐姐"},
	}},
	{"为什么马可以站着睡觉", []struct{ id, gender, age, persona, want string }{
		{"ajun", "男", "青年", "沉稳 警觉 耐力", "儒雅青年"},
		{"xiaomu", "男", "青年", "好奇 爱思考 轻松", "阳光青年"},
	}},
	{"蘑菇为什么有些能吃", []struct{ id, gender, age, persona, want string }{
		{"duoduo", "女", "儿童", "活泼 好奇 稚嫩", "萌丫头"},
		{"boshi", "男", "老年", "博学 和蔼 幽默", "擎苍"},
	}},
	{"变色龙为什么会变色", []struct{ id, gender, age, persona, want string }{
		{"xiaosen", "男", "儿童", "活泼 好奇 直率", "奶气萌娃"},
		{"abian", "男", "少年", "机灵 活泼 爱炫耀", "开朗弟弟"},
	}},
}

// 报告本地匹配在真实角色上的命中率。不设阈值断言——它是量尺，不是关卡；
// 改动匹配规则时看这个数字升还是降。
func TestMatch_真实角色命中率(t *testing.T) {
	hit, total := 0, 0
	for _, s := range realCast {
		used := map[string]bool{}
		for _, c := range s.chars {
			got := Pick(Hint{Gender: c.gender, Age: c.age, Persona: c.persona}, used, c.id)
			used[got.ID] = true
			total++
			if got.Name == c.want {
				hit++
			} else {
				t.Logf("✗ %-10s %s/%s %-16s → %-8s（期望 %s）",
					c.id, c.gender, c.age, c.persona, got.Name, c.want)
			}
		}
	}
	t.Logf("命中 %d/%d", hit, total)
}
