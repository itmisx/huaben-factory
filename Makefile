# 话本工厂 —— 常用开发命令
#
# 底层构建仍由 wails3 的 Taskfile 承担（build/ 下按平台分文件），
# 这里只是把日常最常用的几条包一层，省去记 task 名。
# 想看全部底层任务：wails3 task --list

SHELL := /bin/bash
APP   := huaben-factory
CTL   := bin/hbfctl
PORT  ?= 9245

.DEFAULT_GOAL := help
.PHONY: help dev run build build-windows package package-windows bindings deps ctl doctor demo test test-live check fmt clean

help: ## 显示本帮助
	@echo "话本工厂 —— make <目标>"
	@echo
	@grep -E '^[a-z-]+:.*?## ' $(MAKEFILE_LIST) \
		| awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'
	@echo
	@echo "首次运行：make deps && make dev"

# ── 客户端 ──────────────────────────────────────────────

dev: deps ## 开发模式：热重载，改 Vue 即时生效，改 Go 自动重启
	wails3 dev -config ./build/config.yml -port $(PORT)

build: deps ## 构建当前平台的可执行文件 → bin/
	wails3 task build

run: build ## 构建后直接运行（不带热重载，接近成品行为）
	./bin/$(APP)

package: deps ## 打包分发件（macOS .app / Windows 安装器）
	wails3 task package

# 交叉编译到 Windows。Wails v3 的 Windows 实现是纯 Go（w32 syscall，不需要
# CGO），因此在 macOS 上走 go build 原生交叉编译即可，不必起 Docker。
#
# ARCH 必须写死 amd64：wails3 默认跟随宿主架构，在 Apple Silicon 上不带参数
# 会悄悄产出 Windows ARM64 的包——能构建、能安装，但绝大多数用户跑不起来。
#
# 注意：交叉编译只保证链接通过。WebView2 初始化、路径分隔符、凭据改走 wincred
# 这些真实行为在 macOS 上验证不了，发版前必须在真 Windows 上跑一遍。
build-windows: deps ## 交叉编译 Windows x64 可执行文件 → bin/*.exe
	wails3 task windows:build ARCH=amd64

# 安装器由 NSIS 生成，需要 makensis（brew install makensis）。
# 脚本自带 WebView2 引导：目标机器没有运行时会自动拉取安装。
# 未做代码签名，SmartScreen 会提示「未知发布者」；签名见 wails3 setup signing。
package-windows: deps ## 交叉编译并打成 Windows 安装器 → bin/*-installer.exe
	wails3 task windows:package ARCH=amd64

bindings: ## 重新生成前端 TS 绑定（改了 services 层的导出方法后必跑）
	# 参数必须与 build/Taskfile.yml 里构建流水线用的一致：那边带 -i（生成接口
	# 而非类）和 -clean。少一个 -i 就会产出另一种形态，于是每次构建都把绑定改回去，
	# 制造出与本次改动无关的大片 diff。
	wails3 generate bindings -ts -i -clean=true

deps: frontend/node_modules ## 安装前端依赖（已装则跳过）

frontend/node_modules: frontend/package.json
	cd frontend && npm install
	@touch frontend/node_modules

# ── 无头验证 ────────────────────────────────────────────
# 工作台 UI 落地前，流水线与连通性自检在 GUI 里点不到，用 hbfctl 验证。
# 它与 GUI 共用 ~/.huaben-factory 和同一份钥匙串条目。

ctl: $(CTL) ## 构建命令行工具 hbfctl

$(CTL): $(shell find cmd internal -name '*.go' 2>/dev/null)
	go build -o $(CTL) ./cmd/hbfctl

doctor: ctl ## 体检：各通道就绪度 + 连通性自检（不产生计费）
	./$(CTL) doctor

demo: ctl ## 跑一条完整流水线到成片，全程演示后端：不联网、不计费
	./$(CTL) -demo -force run "光合作用是怎么回事"

# ── 质量 ────────────────────────────────────────────────

test: ## 跑全部单测（联网的实测用例默认跳过）
	go test ./...

test-live: ## 跑实测用例，需要 HBF_TEST_* 环境变量，会产生真实调用与计费
	@[ -n "$$HBF_TEST_DEEPSEEK_KEY$$HBF_TEST_ARK_KEY$$HBF_TEST_ARK_GATEWAY_KEY" ] \
		|| { echo "未设置任何 HBF_TEST_* 变量，无用例可跑"; exit 1; }
	go test ./... -run '真实|探针' -v

fmt: ## 格式化并静态检查
	gofmt -w cmd internal *.go
	go vet ./...
	# Windows 专属文件（internal/proc、store/atomic_windows.go、store/hide_windows.go）
	# 在 mac 上默认完全不被编译，写错一个 syscall 常量要等用户装上才发现。
	# go vet 会对 Windows 标签的文件做类型检查，把这类错误提前到本机。
	GOOS=windows GOARCH=amd64 go vet ./...
	cd frontend && npx vue-tsc --noEmit

check: fmt test ## 提交前的完整检查

clean: ## 清掉构建产物（不动 ~/.huaben-factory 里的数据）
	rm -rf bin frontend/dist
