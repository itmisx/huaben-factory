package orchestr

import (
	"fmt"
	"sync"

	"huaben-factory/internal/model"
)

// Emitter 是事件出口。抽成接口是为了让编排层不 import Wails，
// 从而可以脱离 GUI 单测；生产实现由 services 层用 app.Event.Emit 注入。
type Emitter interface {
	Emit(topic string, data any)
}

// 事件主题。
const (
	// TopicStoryStatus 是全局故事状态广播，应用级订阅一次。
	// 侧栏状态点与列表徽标靠它驱动——没有这个主题，未打开的故事状态无法反映。
	TopicStoryStatus = "app:story-status"
	TopicFfmpeg      = "app:ffmpeg"
	TopicToast       = "app:toast"
)

// StoryTopic 是单个故事的细粒度事件主题，仅在打开该故事的工作台时订阅。
func StoryTopic(storyID string) string { return "story:" + storyID }

// 事件类型。字段名与设计稿定的信封一致，前端 reducer 直接消费。
const (
	EvStage       = "stage"
	EvPanel       = "panel"
	EvLine        = "line"
	EvCompose     = "compose"
	EvError       = "error"
	EvStory       = "story"
	EvStoryStatus = "story-status"
)

type StageEvent struct {
	Type    string           `json:"type"`
	StoryID string           `json:"storyId"`
	Stage   string           `json:"stage"`
	State   model.StageState `json:"state"`
}

type PanelEvent struct {
	Type     string `json:"type"`
	StoryID  string `json:"storyId"`
	PanelID  string `json:"panelId"`
	State    string `json:"state"` // running | done | failed | skipped | queued
	ImageURL string `json:"imageUrl,omitempty"`
	Seed     *int64 `json:"seed,omitempty"`
	Attempt  int    `json:"attempt,omitempty"` // 限流退避时的重试次数
	Error    string `json:"error,omitempty"`
}

type LineEvent struct {
	Type      string   `json:"type"`
	StoryID   string   `json:"storyId"`
	LineKey   string   `json:"lineKey"` // "p02/0"
	State     string   `json:"state"`
	AudioURL  string   `json:"audioUrl,omitempty"`
	DurationS *float64 `json:"durationS,omitempty"`
	Error     string   `json:"error,omitempty"`
}

type ComposeEvent struct {
	Type      string  `json:"type"`
	StoryID   string  `json:"storyId"`
	State     string  `json:"state"`
	Progress  float64 `json:"progress"` // 0–1，由 ffmpeg -progress 的 out_time_ms 换算
	VideoURL  string  `json:"videoUrl,omitempty"`
	PosterURL string  `json:"posterUrl,omitempty"` // 成片首帧，供播放前占位
}

type ErrorEvent struct {
	Type    string         `json:"type"`
	StoryID string         `json:"storyId"`
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Detail  map[string]any `json:"detail,omitempty"`
}

type StoryEvent struct {
	Type    string            `json:"type"`
	StoryID string            `json:"storyId"`
	State   model.StoryStatus `json:"state"`
}

// StoryStatusEvent 走全局主题，载荷刻意精简——它要驱动的是侧栏一个小圆点。
type StoryStatusEvent struct {
	Type      string            `json:"type"`
	ProjectID string            `json:"projectId"`
	StoryID   string            `json:"storyId"`
	Status    model.StoryStatus `json:"status"`
	Stage     string            `json:"stage,omitempty"` // 当前正在执行的阶段
	Done      int               `json:"done,omitempty"`
	Total     int               `json:"total,omitempty"`
}

// Notifier 是系统通知出口。与 Emitter 同理抽成接口：编排层不 import Wails。
//
// 与 Emitter 的区别在收件人——Emitter 发给界面，Notifier 发给操作系统，
// 用户可能根本没在看这个应用。
type Notifier interface {
	Notify(id, title, body string)
}

// Bus 是事件出口：故事级细粒度事件、全局状态广播，以及系统通知。
type Bus struct {
	mu sync.RWMutex
	em Emitter
	nt Notifier
}

func NewBus() *Bus { return &Bus{} }

// SetEmitter 在 Wails 应用就绪后注入真实出口。
// 注入前的事件被丢弃而非阻塞——启动早期的事件没有订阅者，留着也没用。
func (b *Bus) SetEmitter(em Emitter) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.em = em
}

func (b *Bus) emit(topic string, data any) {
	b.mu.RLock()
	em := b.em
	b.mu.RUnlock()
	if em != nil {
		em.Emit(topic, data)
	}
}

func (b *Bus) Stage(storyID, stage string, state model.StageState) {
	b.emit(StoryTopic(storyID), StageEvent{Type: EvStage, StoryID: storyID, Stage: stage, State: state})
}

func (b *Bus) Panel(ev PanelEvent) {
	ev.Type = EvPanel
	b.emit(StoryTopic(ev.StoryID), ev)
}

func (b *Bus) Line(ev LineEvent) {
	ev.Type = EvLine
	b.emit(StoryTopic(ev.StoryID), ev)
}

func (b *Bus) Compose(ev ComposeEvent) {
	ev.Type = EvCompose
	b.emit(StoryTopic(ev.StoryID), ev)
}

func (b *Bus) Error(storyID string, err error) {
	ev := ErrorEvent{Type: EvError, StoryID: storyID, Code: model.CodeInternal, Message: err.Error()}
	if ae, ok := err.(*model.AppError); ok {
		ev.Code, ev.Message, ev.Detail = ae.Code, ae.Message, ae.Detail
	}
	b.emit(StoryTopic(storyID), ev)
}

// Status 同时发两条：故事级终态事件给工作台，全局广播给侧栏与列表。
func (b *Bus) Status(projectID, storyID string, status model.StoryStatus, stage string, done, total int) {
	b.emit(StoryTopic(storyID), StoryEvent{Type: EvStory, StoryID: storyID, State: status})
	b.emit(TopicStoryStatus, StoryStatusEvent{
		Type: EvStoryStatus, ProjectID: projectID, StoryID: storyID,
		Status: status, Stage: stage, Done: done, Total: total,
	})
}

// Emit 直发指定主题，供非故事级事件（如 app:ffmpeg）使用。
func (b *Bus) Emit(topic string, data any) { b.emit(topic, data) }

func (b *Bus) Toast(msg string) { b.emit(TopicToast, map[string]string{"message": msg}) }

// SetNotifier 在 Wails 应用就绪后注入系统通知出口。未注入时 Notify 是空操作。
func (b *Bus) SetNotifier(nt Notifier) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.nt = nt
}

// Notify 发一条系统通知。没有出口就丢弃——与 emit 同样的取舍。
func (b *Bus) Notify(id, title, body string) {
	b.mu.RLock()
	nt := b.nt
	b.mu.RUnlock()
	if nt != nil {
		nt.Notify(id, title, body)
	}
}

// LineKey 构造台词的稳定标识，格式与单步重跑的入参一致。
func LineKey(panelID string, idx int) string { return fmt.Sprintf("%s/%d", panelID, idx) }
