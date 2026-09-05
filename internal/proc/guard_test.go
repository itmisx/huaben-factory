package proc_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// internal/ 下除 proc 包本身外，禁止直接 import "os/exec"。
//
// 为什么要用一条测试来守：起子进程时必须设的两件事（隐藏控制台窗口、独立进程组）
// 都写在同一个 SysProcAttr 指针上，谁后写谁把前面的整体覆盖掉。曾经就是
// composer 里 configureProcGroup 整体赋值，把隐藏标志一并抹掉，合成时 ffmpeg
// 照样弹控制台。
//
// 而这类错误在 macOS 上**验证不出来**——控制台窗口是 Windows 独有现象，本机跑
// 一万遍也毫无异常。所以只能在源码结构上堵死：不给第二个地方碰 exec 的机会。
func TestInternal下只有proc包能直接用osexec(t *testing.T) {
	const allowed = "internal/proc"
	fset := token.NewFileSet()

	var offenders []string
	err := filepath.Walk("../..", func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		rel := filepath.ToSlash(path)
		// 只管 internal/：cmd/ 下是控制台程序，弹不弹窗都无所谓
		if !strings.Contains(rel, "/internal/") && !strings.HasPrefix(rel, "../../internal/") {
			return nil
		}
		if strings.Contains(rel, allowed) || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, perr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if perr != nil {
			t.Fatalf("解析 %s 失败：%v", path, perr)
		}
		for _, im := range f.Imports {
			if p, _ := strconv.Unquote(im.Path.Value); p == "os/exec" {
				offenders = append(offenders, fset.Position(im.Pos()).String())
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range offenders {
		t.Errorf("%s 直接 import 了 os/exec —— 请改用 internal/proc，"+
			"否则 SysProcAttr 会被覆盖，Windows 上弹控制台窗口且 ffmpeg 可能残留", o)
	}
}
