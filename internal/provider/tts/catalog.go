package tts

import (
	"hash/fnv"
	"sort"
	"strings"
)

// VoiceInfo 是一个预置音色及其可匹配的标签。
//
// 音色 ID 全部取自官方的「豆包语音合成模型 2.0 音色列表」（docs 6561/1257544），
// 未经核对的一律不入表——填错的 ID 会让整句合成失败，而失败信息只说音色不存在。
//
// 这里只收 seed-tts-2.0 的中文音色中适合白板科普短片的一档：解说、儿童、
// 少年、青年、中年各留若干，够一条片子里的旁白加两三个角色分得开。
// 完整目录有 181 个中文音色，可经控制台的 ListSpeakers 拉全，但那要另配
// 火山引擎 AK/SK 签名；内置精选表让「自动选音色」零额外凭据即可工作。
// 该类型会穿过 Wails 绑定边界，故按投影约定用 camelCase 标签
// （持久化格式才沿用旧项目的 snake_case，见决策 D5）。
type VoiceInfo struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Gender string   `json:"gender"` // 男 | 女
	Age    string   `json:"age"`    // 儿童 | 少年 | 青年 | 中年 | 老年
	Traits []string `json:"traits"` // 气质关键词，与角色描述做交集
	Narrat bool     `json:"narrator"`
}

var catalog = []VoiceInfo{
	// ── 旁白解说 ──
	{"zh_male_cixingjieshuonan_uranus_bigtts", "磁性解说男声", "男", "中年", []string{"沉稳", "磁性", "解说"}, true},
	{"zh_male_jieshuoxiaoming_uranus_bigtts", "解说小明", "男", "青年", []string{"清晰", "利落", "解说"}, true},
	{"zh_female_zhixingnv_uranus_bigtts", "知性女声", "女", "青年", []string{"知性", "沉静", "解说"}, true},
	{"zh_female_shaoergushi_uranus_bigtts", "少儿故事", "女", "青年", []string{"亲切", "童趣", "讲故事"}, true},
	{"zh_female_xiaoxue_uranus_bigtts", "儿童绘本", "女", "青年", []string{"温柔", "童趣", "讲故事"}, true},

	// ── 儿童 ──
	{"zh_male_naiqimengwa_uranus_bigtts", "奶气萌娃", "男", "儿童", []string{"稚嫩", "活泼", "可爱"}, false},
	{"zh_male_tiancaitongsheng_uranus_bigtts", "天才童声", "男", "儿童", []string{"聪明", "清亮", "好奇"}, false},
	{"zh_female_mengyatou_uranus_bigtts", "萌丫头", "女", "儿童", []string{"稚嫩", "活泼", "可爱"}, false},
	{"zh_female_yingtaowanzi_uranus_bigtts", "樱桃丸子", "女", "儿童", []string{"俏皮", "天真", "可爱"}, false},

	// ── 少年 / 青年 ──
	{"zh_male_shaonianzixin_uranus_bigtts", "少年梓辛", "男", "少年", []string{"清朗", "好奇", "轻快"}, false},
	{"zh_male_kailangdidi_uranus_bigtts", "开朗弟弟", "男", "少年", []string{"开朗", "轻快", "热情"}, false},
	{"zh_male_yangguangqingnian_uranus_bigtts", "阳光青年", "男", "青年", []string{"阳光", "轻快", "热情"}, false},
	{"zh_male_huolixiaoge_uranus_bigtts", "活力小哥", "男", "青年", []string{"活力", "爽朗", "热情"}, false},
	{"zh_male_ruyaqingnian_uranus_bigtts", "儒雅青年", "男", "青年", []string{"儒雅", "斯文", "沉静", "温和", "厚重"}, false},
	{"zh_female_kailangjiejie_uranus_bigtts", "开朗姐姐", "女", "青年", []string{"开朗", "热情", "明亮"}, false},
	{"zh_female_qingxinnvsheng_uranus_bigtts", "清新女声", "女", "青年", []string{"清新", "轻快", "明亮"}, false},
	{"zh_female_linjianvhai_uranus_bigtts", "邻家女孩", "女", "少年", []string{"亲切", "自然", "轻快"}, false},
	{"zh_female_qiaopinv_uranus_bigtts", "俏皮女声", "女", "青年", []string{"俏皮", "活泼", "灵动"}, false},

	// ── 中年 / 长者 ──
	{"zh_male_yuanboxiaoshu_uranus_bigtts", "渊博小叔", "男", "中年", []string{"渊博", "沉稳", "耐心"}, false},
	{"zh_male_gaolengchenwen_uranus_bigtts", "高冷沉稳", "男", "中年", []string{"沉稳", "冷静", "威严"}, false},
	{"zh_female_wenroumama_uranus_bigtts", "温柔妈妈", "女", "中年", []string{"温柔", "耐心", "亲切"}, false},
	{"zh_female_cancan_uranus_bigtts", "知性灿灿", "女", "中年", []string{"知性", "从容", "沉静"}, false},
	{"zh_female_popo_uranus_bigtts", "婆婆", "女", "老年", []string{"慈祥", "苍老", "缓慢"}, false},
}

// Catalog 返回内置音色目录的副本。
func Catalog() []VoiceInfo {
	out := make([]VoiceInfo, len(catalog))
	copy(out, catalog)
	return out
}

// Hint 是从角色描述里提炼的择音线索。
type Hint struct {
	Gender  string
	Age     string
	Persona string // 自由文本，与 Traits 做包含匹配
	Narrat  bool   // 旁白
}

// traitScore 计算气质契合度。
//
// 只做整词包含是不够的：中文近义词常常只差一个字（「沉稳」对「沉静」、
// 「憨厚」对「敦厚」），整词匹配全部落空，结果是同性别同年龄的候选一律同分，
// 只能靠散列瞎选——实测「温和、憨厚、沉稳」的大象因此选到了「活力小哥」。
// 故整词命中记 3 分，单字重合记 1 分，让近义词也能把分数拉开。
func traitScore(v VoiceInfo, persona string) int {
	if persona == "" {
		return 0
	}
	n := 0
	for _, t := range v.Traits {
		if strings.Contains(persona, t) {
			n += 3
			continue
		}
		for _, r := range t {
			if strings.ContainsRune(persona, r) {
				n++
				break // 一个词至多记一次，避免叠字词虚高
			}
		}
	}
	return n
}

// score 给候选音色打分。性别权重最高——性别错了，其余再贴切也不能用。
func score(v VoiceInfo, h Hint) int {
	n := 0
	if h.Gender != "" && v.Gender == h.Gender {
		n += 6
	}
	if h.Age != "" && v.Age == h.Age {
		n += 3
	}
	if h.Narrat == v.Narrat {
		n += 4
	}
	return n + traitScore(v, h.Persona)
}

// Pick 依线索挑一个音色，跳过 used 里已被占用的。
//
// 同分时按 key 的散列选择而非固定取第一个：否则一篇里性别年龄相同的两个角色，
// 会双双落到目录里的同一条上，听起来像同一个人。used 也是为此——
// 角色之间必须听得出区别，这比「每个角色都拿到最优解」更要紧。
func Pick(h Hint, used map[string]bool, key string) VoiceInfo {
	type cand struct {
		v VoiceInfo
		s int
	}
	var best []cand
	top := -1
	for _, v := range catalog {
		if used[v.ID] {
			continue
		}
		s := score(v, h)
		if s > top {
			top, best = s, []cand{{v, s}}
		} else if s == top {
			best = append(best, cand{v, s})
		}
	}
	if len(best) == 0 {
		// 目录被占满：退回第一个，宁可重复也不要返回空音色 ID
		return catalog[0]
	}
	sort.Slice(best, func(i, j int) bool { return best[i].v.ID < best[j].v.ID })
	hsh := fnv.New32a()
	_, _ = hsh.Write([]byte(key))
	return best[int(hsh.Sum32())%len(best)].v
}
