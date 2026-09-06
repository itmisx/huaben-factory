package text

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"huaben-factory/internal/model"
)

// voiceSelectTimeout 独立于编剧的超时。
//
// 编剧那边默认 600 秒，是因为出一份十几格的分镜确实要好几分钟。选音色不同：
// 输入是一张小表，输出是几个 ID，不需要长思考。等太久不如直接退回本地匹配——
// 它本来就是这一步的兜底，而且结果不差。
const voiceSelectTimeout = 60 * time.Second

const voiceSystemPrompt = `你是配音导演。给定若干角色与一份可选音色表，为每个角色挑一把最贴合的音色。

规则：
1. 只能从音色表里选，voice_id 必须与表中完全一致，不得改写或臆造
2. 一把音色只能给一个角色，不得重复
3. 优先看气质是否贴合，其次才是性别与年龄——性别年龄已由表内标注，重复比对没有意义
4. 输出严格的 JSON，不要任何解释文字

输出格式：
{"picks":[{"character_id":"角色ID","voice_id":"音色ID"}]}`

type voicePicks struct {
	Picks []struct {
		CharacterID string `json:"character_id"`
		VoiceID     string `json:"voice_id"`
	} `json:"picks"`
}

// SelectVoices 让模型为角色挑音色。见接口注释：任何失败都只是退回本地匹配。
func (d *DeepSeek) SelectVoices(ctx context.Context, cast []model.Character, opts []VoiceOption) (map[string]string, error) {
	if d.APIKey == "" || len(cast) == 0 || len(opts) == 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, voiceSelectTimeout)
	defer cancel()

	out, err := d.chat(ctx, []chatMsg{
		{Role: "system", Content: voiceSystemPrompt},
		{Role: "user", Content: buildVoicePrompt(cast, opts)},
	}, 0)
	if err != nil {
		return nil, err
	}
	if out.Truncated {
		return nil, model.Errf(model.CodeInvalidInput, "选音色的输出被截断")
	}

	var p voicePicks
	if err := json.Unmarshal([]byte(trimToJSON(out.Raw)), &p); err != nil {
		return nil, model.Wrap(err, model.CodeSchemaInvalid,
			"选音色的输出不是合法 JSON；实际输出开头：%s", truncate(out.Raw, 200))
	}
	got := make(map[string]string, len(p.Picks))
	for _, x := range p.Picks {
		if x.CharacterID != "" && x.VoiceID != "" {
			got[x.CharacterID] = x.VoiceID
		}
	}
	return got, nil
}

func buildVoicePrompt(cast []model.Character, opts []VoiceOption) string {
	var b strings.Builder
	b.WriteString("角色：\n")
	for _, c := range cast {
		fmt.Fprintf(&b, "- id=%s 名字=%s 性别=%s 年龄=%s 气质=%s",
			c.ID, c.Name, c.Gender, c.Age, c.Persona)
		if c.Appearance != "" {
			fmt.Fprintf(&b, " 外貌=%s", c.Appearance)
		}
		b.WriteString("\n")
	}
	b.WriteString("\n可选音色：\n")
	for _, v := range opts {
		fmt.Fprintf(&b, "- id=%s 名称=%s 性别=%s 年龄=%s 气质=%s\n",
			v.ID, v.Name, v.Gender, v.Age, strings.Join(v.Traits, "、"))
	}
	return b.String()
}
