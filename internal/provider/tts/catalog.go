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
	// 擎苍的 narrator 位刻意留 false。它在官方目录里归「角色扮演」，我们也只拿它
	// 当角色音色用：旁白另有 5 个候选、且由配置直接指定，不从这里挑。
	// 标 true 反而会害了它——score 里 h.Narrat == v.Narrat 给 4 分，而角色匹配时
	// Hint.Narrat 恒为 false，标 true 就白丢 4 分，「老年男性」这一格又会被
	// 中年的渊博小叔顶掉（13 : 11）。
	{"zh_male_qingcang_uranus_bigtts", "擎苍", "男", "老年", []string{"苍劲", "浑厚", "沧桑"}, false},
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
	Persona string // 气质关键词，短，可做单字近义匹配
	Desc    string // 形象描述，长，只做整词匹配——见 traitScore
	Narrat  bool   // 旁白
}

// 年龄由近及远：相邻档位还能凑合，隔得远就不行。
// 「少年」配到「中年」的音色，听感差得比气质不合远得多。
var ageOrder = []string{"儿童", "少年", "青年", "中年", "老年"}

func ageScore(want, got string) int {
	if want == "" || got == "" {
		return 0
	}
	wi, gi := -1, -1
	for i, a := range ageOrder {
		if a == want {
			wi = i
		}
		if a == got {
			gi = i
		}
	}
	if wi < 0 || gi < 0 {
		return 0
	}
	switch d := wi - gi; {
	case d == 0:
		return 5
	case d == 1 || d == -1:
		return 2
	case d == 2 || d == -2:
		// 差两档要真扣分，不能只是「不给分」。
		// 不扣的话，一个气质贴切但年龄差两档的候选，会压过年龄正好、
		// 气质无交集的那个——实测「女/少年」的角色因此被「温柔妈妈」
		// （女/中年）顶掉了「邻家女孩」（女/少年）。
		return -3
	default:
		return -6
	}
}

// traitScore 计算气质契合度，上限 traitCap。
//
// 三档打分：整词命中 3 分、近义命中 2 分、只出现在外貌描述里 1 分。
// 三档必须拉开——挤在一起就会一堆候选同分，最终由散列裁决，那不是匹配。
//
// 曾经的做法是整词落空后退化成**单字重合**记 1 分。它当初确实修好了
// 「沉稳」对「沉静」这类近义落空，但同时把「活力」对「耐力」也判成了命中——
// 一个字的偶然重合与真正的近义拿同样的分。实测「男/青年/沉稳 警觉 耐力」
// 因此三方同分（含年龄差一档的渊博小叔），最终瞎选。现改用显式的近义词表。
//
// 上限仍在：气质再贴切也不该盖过性别与年龄。取 6 是有约束的——
// 低于 5 时两处整词命中（6 分）与两处近义命中（4 分）会被压平，
// 实测「女/儿童/活泼 好奇 稚嫩」因此在萌丫头与樱桃丸子之间瞎选。
const traitCap = 6

var synonyms = map[string][]string{
	"沉稳": {"沉静", "稳重", "厚重", "沉着", "冷静", "从容", "淡定", "内敛", "警觉"},
	"沉静": {"沉稳", "安静", "内敛", "冷静"},
	"活泼": {"俏皮", "灵动", "跳脱", "好动", "机灵", "顽皮", "调皮"},
	"俏皮": {"活泼", "灵动", "顽皮", "调皮", "爱炫耀"},
	"灵动": {"机灵", "活泼", "伶俐"},
	"温柔": {"温和", "柔和", "和蔼", "体贴", "轻柔"},
	"温和": {"温柔", "和蔼", "平和"},
	"亲切": {"爱孩子", "友善", "和善", "黏人", "热心", "和蔼"},
	"耐心": {"耐力", "包容", "有耐心"},
	"好奇": {"爱提问", "求知", "爱问", "探究", "爱思考", "好问"},
	"聪明": {"爱思考", "机智", "睿智", "天才", "爱提问", "博学"},
	"开朗": {"阳光", "爽朗", "外向", "乐观", "勇敢", "大方"},
	"阳光": {"开朗", "乐观", "明朗", "轻松"},
	"爽朗": {"开朗", "豪爽"},
	"热情": {"热心", "积极", "勤劳", "主动"},
	"轻快": {"轻松", "明快", "欢快", "轻盈"},
	"清朗": {"清澈", "澄澈", "清亮", "清新"},
	"清新": {"清澈", "澄澈", "清爽"},
	"清亮": {"清澈", "澄澈", "响亮"},
	"稚嫩": {"天真", "幼稚", "纯真", "稚气"},
	"可爱": {"讨喜", "萌", "天真"},
	"天真": {"稚嫩", "纯真", "单纯", "直率"},
	"渊博": {"博学", "学识", "见多识广"},
	"慈祥": {"和蔼", "慈爱", "亲和"},
	"苍老": {"年迈", "沧桑", "年长"},
	"沧桑": {"苍老", "年迈", "阅历"},
	"浑厚": {"厚重", "低沉", "醇厚"},
	"苍劲": {"有力", "遒劲"},
	"儒雅": {"斯文", "文雅", "温润", "书卷"},
	"斯文": {"儒雅", "文雅"},
	"威严": {"严肃", "高冷", "冷峻", "威仪"},
	"知性": {"理性", "睿智", "知书"},
	"童趣": {"童真", "稚气"},
	"利落": {"干练", "麻利", "果断"},
	"清晰": {"清楚", "分明"},
	"磁性": {"低沉", "醇厚"},
	"厚重": {"沉稳", "浑厚", "低沉"},
}

func traitScore(v VoiceInfo, h Hint) int {
	n := 0
	for _, t := range v.Traits {
		switch {
		case h.Persona != "" && strings.Contains(h.Persona, t):
			n += 3
		case h.Persona != "" && matchesSynonym(t, h.Persona):
			n += 2
		case h.Desc != "" && strings.Contains(h.Desc, t):
			n++
		}
	}
	if n > traitCap {
		n = traitCap
	}
	return n
}

func matchesSynonym(trait, persona string) bool {
	for _, alt := range synonyms[trait] {
		if strings.Contains(persona, alt) {
			return true
		}
	}
	return false
}

// score 给候选音色打分。性别权重最高——性别错了，其余再贴切也不能用。
func score(v VoiceInfo, h Hint) int {
	n := 0
	if h.Gender != "" && v.Gender == h.Gender {
		n += 6
	}
	n += ageScore(h.Age, v.Age)
	if h.Narrat == v.Narrat {
		n += 4
	}
	return n + traitScore(v, h)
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

// Known 判断音色 ID 是否在预置目录内。
// 模型挑出来的 ID 必须过这一关——它一定会编，而编出来的 ID 只会在配音那步
// 由服务端报「音色不存在」，那时整格已经白跑。
func Known(id string) bool {
	for _, v := range catalog {
		if v.ID == id {
			return true
		}
	}
	return false
}
