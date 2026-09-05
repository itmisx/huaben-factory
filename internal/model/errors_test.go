package model

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// Wrap 必须把底层错误同时放进 Detail，否则它过不了绑定边界。
// cause 字段不导出，序列化后就没了——Windows 上那个偶发的 story.json 保存失败
// 之所以长期说不清成因，正是因为真正的 OS 错误从未到达界面。
func TestWrap_底层错误进入Detail(t *testing.T) {
	base := errors.New("Access is denied.")
	e := Wrap(base, CodeInternal, "写入 story.json 失败")

	if got := e.Detail["cause"]; got != base.Error() {
		t.Errorf(`Detail["cause"] = %v，期望 %q`, got, base.Error())
	}
	// Unwrap 仍要能拿到原错误，errors.Is 依赖它
	if !errors.Is(e, base) {
		t.Error("errors.Is 找不到底层错误，Unwrap 被破坏了")
	}

	// 序列化后 cause 必须还在——这正是修复的要点
	b, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "Access is denied.") {
		t.Errorf("序列化结果里没有底层错误：%s", b)
	}
}

func TestWrap_nil底层错误不写Detail(t *testing.T) {
	e := Wrap(nil, CodeInternal, "无底层错误")
	if _, ok := e.Detail["cause"]; ok {
		t.Error("底层错误为 nil 时不该写 Detail")
	}
}
