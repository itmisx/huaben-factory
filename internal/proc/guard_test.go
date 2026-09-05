package proc_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 凡是起子进程的函数，都必须调用 proc.Hide。
//
// 这条规则在 macOS 上验证不了——控制台窗口是 Windows 独有的现象，漏掉一处，
// 本机跑一万遍也看不出异常，只有 Windows 用户会看到黑框一闪。所以用一条
// 结构性测试把它钉住：日后谁新写一个 exec.Command 忘了 Hide，这里就会红。
func TestExec调用必须先隐藏控制台(t *testing.T) {
	root := filepath.Join("..", "..", "internal")
	fset := token.NewFileSet()

	var offenders []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		if strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, perr := parser.ParseFile(fset, path, nil, 0)
		if perr != nil {
			t.Fatalf("解析 %s 失败：%v", path, perr)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			var spawns, hides bool
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				pkg, ok := sel.X.(*ast.Ident)
				if !ok {
					return true
				}
				switch {
				case pkg.Name == "exec" && strings.HasPrefix(sel.Sel.Name, "Command"):
					spawns = true
				case pkg.Name == "proc" && sel.Sel.Name == "Hide":
					hides = true
				}
				return true
			})
			if spawns && !hides {
				offenders = append(offenders,
					fset.Position(fn.Pos()).String()+" "+fn.Name.Name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range offenders {
		t.Errorf("%s 起了子进程但没调用 proc.Hide —— Windows 上会闪控制台窗口", o)
	}
}
