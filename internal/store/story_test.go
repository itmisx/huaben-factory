package store

import (
	"errors"
	"strconv"
	"sync"
	"testing"
)

// 读写并发不得读出错误，也不得读出半截状态。
//
// 这条对应用户在 Windows 上看到的现象：剧本分镜明明生成完整了，右下角却弹
// 「story.json 解析失败」。一个阶段刚结束，界面就会回来重新拉一次故事，
// 而编排器正在写下一个阶段的状态——此前读侧不加锁，Windows 上并发的
// ReadFile 与 MoveFileEx 会互相撞。
//
// 说明这条测试测得到什么、测不到什么：
//
// 它能钉住「并发读写不报错、不读出半截状态」，也能在 -race 下抓到 Go 层的
// 数据竞争。但它**在 macOS 上无法复现真实故障**——类 Unix 的 rename 对已打开
// 的句柄无感，读侧加不加锁都能通过。真正的失败模式是 Windows 上 ReadFile 与
// MoveFileEx 互撞，这里造不出来。
//
// 也就是说：读锁是按机制推出来的修复，不是这条测试逼出来的。留着它是为了
// 防止写侧的锁被误删，以及防止将来引入 Go 层竞争。
func TestLoadStory_读写并发(t *testing.T) {
	st := New(NewPathsAt(t.TempDir()))
	if err := st.Load(); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateProject("p1", "科普", "", ""); err != nil {
		t.Fatal(err)
	}
	story, err := st.CreateStory("p1", "s1", "标题", "命题", "")
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 200)

	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			story.Title = "标题" + strconv.Itoa(i)
			if err := st.SaveStory(story); err != nil {
				errs <- err
				return
			}
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			got, err := st.LoadStory("p1", "s1")
			if err != nil {
				errs <- err
				return
			}
			// 读到的必须是某一次完整的写入，不能是半截
			if got.StoryID != "s1" || got.Title == "" {
				errs <- errors.New("读到不完整的故事：" + got.StoryID + "/" + got.Title)
				return
			}
		}
	}()

	wg.Wait()
	close(errs)
	for e := range errs {
		t.Errorf("并发读写出错：%v", e)
	}
}
