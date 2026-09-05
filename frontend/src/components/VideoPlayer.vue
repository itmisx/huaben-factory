<script setup lang="ts">
// 自绘控制条，不用 <video controls>。
//
// 原生控件在 macOS 由 WKWebView 绘制、在 Windows 由 WebView2 绘制，两边的
// 布局与配色都不一样，也不受设计令牌约束——音量键跑到右上角就是这么来的。
// 自绘换来两平台一致，代价是这一百来行。
import { computed, onUnmounted, ref, watch } from 'vue'

const props = defineProps<{ src: string; poster?: string }>()

const el = ref<HTMLVideoElement | null>(null)
const playing = ref(false)
const cur = ref(0)
const dur = ref(0)
const volume = ref(1)
const muted = ref(false)
const dragging = ref(false)
const zoomed = ref(false)

// 封面是否真的存在。不能只看「有没有传 URL」——URL 是前端按约定拼的，
// 文件在不在是另一回事；<video> 的 poster 加载失败又不冒任何事件，
// 于是曾经出现过「传了一个 404 的封面，把兜底逻辑也一并挡掉」的黑屏。
// 这里先用 Image 探一次，探失败才回到轻推播放头的老路上。
const posterOK = ref(false)

watch(
  () => props.poster,
  (url) => {
    posterOK.value = false
    if (!url) {
      nudge()
      return
    }
    const probe = new Image()
    probe.onload = () => {
      posterOK.value = true
    }
    probe.onerror = () => {
      posterOK.value = false
      nudge()
    }
    probe.src = url
  },
  { immediate: true },
)

// 换片源要显式重来一遍。
//
// 重新合成后成片是原地覆盖，调用方靠给 URL 加版本号来换 src。但只换 src 属性
// 并不能让这一层跟着走：进度条、时长、播放态都还是上一条片子的读数，看上去
// 像新片子继承了旧进度。load() 让 <video> 重新走一遍资源加载，
// 三个读数则由随后的 loadedmetadata / timeupdate 事件填回来。
watch(
  () => props.src,
  () => {
    playing.value = false
    cur.value = 0
    dur.value = 0
    el.value?.load()
  },
)

const pct = computed(() => (dur.value > 0 ? (cur.value / dur.value) * 100 : 0))

function clock(s: number): string {
  if (!isFinite(s) || s < 0) s = 0
  const m = Math.floor(s / 60)
  const r = Math.floor(s % 60)
  return `${String(m).padStart(2, '0')}:${String(r).padStart(2, '0')}`
}

function toggle() {
  const v = el.value
  if (!v) return
  if (v.paused) void v.play()
  else v.pause()
}

/** 进度条按点击位置换算时间；拖动期间不让 timeupdate 把滑块拽回去。 */
function seekFrom(e: MouseEvent, track: HTMLElement) {
  const v = el.value
  if (!v || !dur.value) return
  const r = track.getBoundingClientRect()
  const ratio = Math.min(1, Math.max(0, (e.clientX - r.left) / r.width))
  v.currentTime = ratio * dur.value
  cur.value = v.currentTime
}

function onTrackDown(e: MouseEvent) {
  const track = e.currentTarget as HTMLElement
  dragging.value = true
  seekFrom(e, track)
  const move = (ev: MouseEvent) => seekFrom(ev, track)
  const up = () => {
    dragging.value = false
    window.removeEventListener('mousemove', move)
    window.removeEventListener('mouseup', up)
  }
  window.addEventListener('mousemove', move)
  window.addEventListener('mouseup', up)
}

const volDragging = ref(false)

/** 垂直音量条：自下而上，按点击位置换算音量。 */
function volFrom(e: MouseEvent, track: HTMLElement) {
  const v = el.value
  if (!v) return
  const r = track.getBoundingClientRect()
  // 从底部往上算：视觉上满格在上
  const ratio = Math.min(1, Math.max(0, (r.bottom - e.clientY) / r.height))
  volume.value = ratio
  v.volume = ratio
  // 拖到 0 视作静音，拖离 0 自动解除——否则用户要点两处才能出声
  v.muted = ratio === 0
  muted.value = v.muted
}

function onVolDown(e: MouseEvent) {
  const track = e.currentTarget as HTMLElement
  volDragging.value = true
  volFrom(e, track)
  const move = (ev: MouseEvent) => volFrom(ev, track)
  const up = () => {
    volDragging.value = false
    window.removeEventListener('mousemove', move)
    window.removeEventListener('mouseup', up)
  }
  window.addEventListener('mousemove', move)
  window.addEventListener('mouseup', up)
}

function toggleMute() {
  const v = el.value
  if (!v) return
  v.muted = !v.muted
  muted.value = v.muted
  if (!v.muted && v.volume === 0) {
    v.volume = 1
    volume.value = 1
  }
}

/**
 * 应用内放大，而非 Fullscreen API。
 *
 * 原生全屏依赖 WebView 是否开了 element fullscreen：macOS 的 WKWebView 默认
 * 并不保证开启，Windows 的 WebView2 行为又不同；而 requestFullscreen 失败是
 * 一个 rejected promise，先前直接 void 掉，于是「点了没反应且没有报错」。
 * 改为铺满应用窗口的覆盖层：两平台行为一致，也不依赖任何 WebView 能力。
 */
function toggleZoom() {
  zoomed.value = !zoomed.value
}

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') zoomed.value = false
}

watch(zoomed, (on) => {
  if (on) window.addEventListener('keydown', onKey, true)
  else window.removeEventListener('keydown', onKey, true)
})

function onTime() {
  if (!dragging.value && el.value) cur.value = el.value.currentTime
}
function onMeta() {
  const v = el.value
  if (!v) return
  dur.value = v.duration
  nudge()
}

/**
 * 没有可用封面时的兜底：<video> 在播放前是否绘制首帧，WKWebView 与 WebView2
 * 各行其是，常常只是一块黑。轻推一下播放头可逼它解出一帧。
 */
function nudge() {
  const v = el.value
  if (!v || posterOK.value) return
  if (v.readyState < 1 || v.currentTime !== 0) return
  try {
    v.currentTime = 0.001
  } catch {
    // 某些实现在 metadata 未就绪时会抛，忽略即可——最差不过是保持黑底
  }
}

onUnmounted(() => {
  el.value?.pause()
  window.removeEventListener('keydown', onKey, true)
})
</script>

<template>
  <div class="player" :class="{ zoomed }">
    <video
      ref="el" :src="src" :poster="posterOK ? poster : undefined" preload="metadata"
      @click="toggle"
      @play="playing = true" @pause="playing = false"
      @timeupdate="onTime" @loadedmetadata="onMeta"
    />

    <div class="bar">
      <button class="icon" :title="playing ? '暂停' : '播放'" @click="toggle">
        <svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true">
          <path v-if="!playing" d="M4 2.5v11l9-5.5z" fill="currentColor" />
          <g v-else fill="currentColor"><rect x="4" y="2.5" width="3" height="11" rx="1" /><rect x="9" y="2.5" width="3" height="11" rx="1" /></g>
        </svg>
      </button>

      <span class="time mono">{{ clock(cur) }}</span>

      <div class="track" @mousedown="onTrackDown">
        <div class="fill" :style="{ width: `${pct}%` }" />
        <i class="knob" :style="{ left: `${pct}%` }" />
      </div>

      <span class="time mono dim">{{ clock(dur) }}</span>

      <!-- 音量：默认只露一个图标，悬停时在其正上方竖着弹出音量条。
           拖动期间强制保持展开，否则指针一旦滑出包裹区，弹层收起、拖动也就断了。 -->
      <div class="vol-wrap" :class="{ open: volDragging }">
        <button class="icon" :title="muted ? '取消静音' : '静音'" @click="toggleMute">
          <svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true">
            <path d="M3 6h2.5L9 3v10L5.5 10H3z" fill="currentColor" />
            <template v-if="!muted">
              <path d="M11 5.6a3.4 3.4 0 0 1 0 4.8" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" />
              <path d="M12.8 3.8a6 6 0 0 1 0 8.4" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" />
            </template>
            <path v-else d="M11.2 6l3.2 4M14.4 6l-3.2 4" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" fill="none" />
          </svg>
        </button>

        <div class="vol-pop">
          <div class="vol-track" @mousedown.stop="onVolDown">
            <div class="vol-fill" :style="{ height: `${(muted ? 0 : volume) * 100}%` }" />
            <i class="vol-knob" :style="{ bottom: `${(muted ? 0 : volume) * 100}%` }" />
          </div>
        </div>
      </div>

      <button class="icon" :title="zoomed ? '还原（Esc）' : '放大'" @click="toggleZoom">
        <svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true">
          <path
            v-if="!zoomed" d="M2 6V2.6h3.4M14 6V2.6h-3.4M2 10v3.4h3.4M14 10v3.4h-3.4"
            fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"
          />
          <path
            v-else d="M5.6 2.6V6H2.2M10.4 2.6V6h3.4M5.6 13.4V10H2.2M10.4 13.4V10h3.4"
            fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"
          />
        </svg>
      </button>
    </div>
  </div>
</template>

<style scoped>
.player { background: #000; }
video { width: 100%; display: block; max-height: 52vh; cursor: pointer; }

/* 放大态：铺满应用窗口。层级压在提示条（80）之下，运行失败的提示仍要看得见 */
.player.zoomed {
  position: fixed; inset: 0; z-index: 70;
  display: flex; flex-direction: column;
  background: #000;
}
.player.zoomed video { flex: 1; max-height: none; min-height: 0; object-fit: contain; }

.bar {
  display: flex; align-items: center; gap: 10px;
  height: 42px; padding: 0 14px;
  background: var(--surface); border-top: 1px solid var(--line);
}
.icon {
  height: 26px; width: 26px; padding: 0; flex: none;
  background: transparent; border: none; border-radius: var(--r-ctl);
  color: var(--fg-2); display: grid; place-items: center;
}
.icon:hover { background: var(--card-hi); color: var(--fg); }
.time { font-size: 11px; flex: none; }

.track {
  flex: 1; height: 14px; position: relative; cursor: pointer;
  display: flex; align-items: center;
}
.track::before {
  content: ''; position: absolute; left: 0; right: 0; height: 3px;
  background: var(--line-hi); border-radius: 2px;
}
.fill { position: absolute; left: 0; height: 3px; background: var(--accent); border-radius: 2px; }
.knob {
  position: absolute; width: 9px; height: 9px; border-radius: 50%;
  background: var(--accent); transform: translateX(-50%);
  opacity: 0; transition: opacity .12s;
}
.track:hover .knob { opacity: 1; }

/* 音量：range 的原生外观两平台不一致，竖排更是各家实现不一
   （WebKit 的 -webkit-appearance: slider-vertical 已被 Chrome 废弃），
   因此和进度条一样自绘，换来两平台一致。 */
.vol-wrap { position: relative; flex: none; }
.vol-pop {
  position: absolute; left: 50%; bottom: 100%; transform: translateX(-50%);
  /* 底部留白兼作「桥」：指针从图标移向弹层时不会掠过空隙而丢失 hover */
  padding: 10px 8px 8px;
  background: var(--card); border: 1px solid var(--line-hi);
  border-radius: var(--r-btn); box-shadow: 0 8px 24px rgba(0, 0, 0, .45);
  opacity: 0; visibility: hidden; transition: opacity .12s;
}
.vol-wrap:hover .vol-pop,
.vol-wrap.open .vol-pop { opacity: 1; visibility: visible; }

.vol-track {
  width: 14px; height: 76px; position: relative; cursor: pointer;
  display: flex; justify-content: center;
}
.vol-track::before {
  content: ''; position: absolute; top: 0; bottom: 0; width: 3px;
  background: var(--line-hi); border-radius: 2px;
}
.vol-fill {
  position: absolute; bottom: 0; width: 3px;
  background: var(--accent); border-radius: 2px;
}
.vol-knob {
  position: absolute; width: 9px; height: 9px; border-radius: 50%;
  background: var(--accent); transform: translateY(50%);
}
</style>
