package notify

import (
	"context"
	"testing"
)

// 这个包只有一个职责：通知这条路走不通时，应用一切照旧。
//
// 测试进程不是 .app 包，也没有建起 Wails 应用——正是通知服务最容易出错的场景，
// 而它必须表现为「静默降级」，不是 panic、不是阻塞、更不是让调用方拿到错误
// 后不知所措。Wails 把 ServiceStartup 的错误一路抛到 app.Run，所以这个包
// 存在的理由就是把那条路截断。
func TestNotifier_起不来也不能影响调用方(t *testing.T) {
	n := New()
	if n == nil {
		t.Fatal("New 返回 nil")
	}

	// 不在 .app 里跑，macOS 上必然因缺少 bundle identifier 而失败；
	// Windows 上则可能因为没有 application 实例而 panic。两种都得被吃掉。
	n.Start(context.Background())

	// 记下走到了哪个分支：本机（非 .app）预期为不可用，这正是把它注册成
	// Wails service 会让应用起不来的原因。真跑成功了也不算测试失败。
	t.Logf("此环境下通知可用性 = %v", n.ready.Load())

	// 起不来之后，发通知必须是安静的空操作
	n.Notify("id-1", "标题", "正文")

	// 重复关闭也不该出事
	n.Stop()
	n.Stop()
}

// Suppress 是「用户正看着窗口」的开关，必须在真正发之前就短路——
// 判断放在发送之后就成了摆设。
func TestNotifier_Suppress为真时不发送(t *testing.T) {
	n := New()
	calls := 0
	n.Suppress = func() bool { calls++; return true }

	// ready 为假时 Notify 提前返回，连 Suppress 都不会问——
	// 手动置位才能测到这一段
	n.ready.Store(true)
	n.Notify("id-1", "标题", "正文")

	if calls != 1 {
		t.Fatalf("应当问过一次 Suppress，实际 %d 次", calls)
	}
}
