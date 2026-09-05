package services

import (
	"testing"

	"huaben-factory/internal/model"
)

// 目标时长此前只有前端 input 的 min/max，后端一行不查。
// 一个过大的时长不会在提交时报错，而是在编剧那步反复超时后才失败——
// 用户看到的是「超时」，看不出真实原因是「这个时长根本做不出来」。
func TestValidDuration(t *testing.T) {
	cases := []struct {
		d  int
		ok bool
	}{
		{0, true},   // 0 表示沿用默认，不算错
		{15, true},  // 下界
		{60, true},  // 常用
		{180, true}, // 上界
		{14, false},
		{181, false},
		{600, false}, // 曾经界面允许，实际必然失败
		{-1, false},
	}
	for _, c := range cases {
		err := validDuration(c.d)
		if c.ok && err != nil {
			t.Errorf("%d 秒应被接受，实得：%v", c.d, err)
		}
		if !c.ok {
			if err == nil {
				t.Errorf("%d 秒应被拒绝", c.d)
			} else if model.CodeOf(err) != model.CodeInvalidInput {
				t.Errorf("%d 秒的错误码 = %s，期望 %s", c.d, model.CodeOf(err), model.CodeInvalidInput)
			}
		}
	}
}
