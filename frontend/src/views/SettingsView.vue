<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import StatusDot from '../components/StatusDot.vue'
import { ConfigService, SystemService } from '../../bindings/huaben-factory/internal/services'
import type { SettingsView, TestResult } from '../../bindings/huaben-factory/internal/services/models'
import type { Field } from '../../bindings/huaben-factory/internal/config/models'
import type { Ready } from '../../bindings/huaben-factory/internal/orchestr/models'
import type { Tone } from '../lib/format'
import { attempt, ffmpeg, appInfo, toast, refreshStoryDefaults } from '../lib/store'

// 表单结构完全由后端的字段元数据驱动：前后端两处维护同一份表单必然漂移。
const view = ref<SettingsView | null>(null)
const draft = ref<Record<string, string>>({})

/** 绑定表返回的 map 每个值在 TS 里都是 optional，铺平成确定的字符串再进表单。 */
function flatten(v: { [_ in string]?: string } | null | undefined): Record<string, string> {
  const out: Record<string, string> = {}
  for (const [k, val] of Object.entries(v ?? {})) out[k] = val ?? ''
  return out
}
const group = ref('文本')
const busy = ref(false)
const testing = ref('')
const results = ref<Record<string, TestResult>>({})

const fields = computed<Field[]>(() => view.value?.fields ?? [])

// 「关于」不是后端的字段组，而是接在分组后面的一栏只读信息。
// 运行环境原先挂在侧栏底部，那里既放不下路径也没法操作，挪到这里。
const ABOUT = '关于'
const groups = computed(() => [...new Set(fields.value.map((f) => f.group)), ABOUT])
const ready = computed<Ready | null>(() => view.value?.ready ?? null)

// 组 → 通道，用于把就绪度与自检按钮挂到对应分组上
const CHANNEL: Record<string, keyof Ready> = {
  文本: 'text', 图像: 'image', 语音: 'tts', 合成: 'compose',
}

const groupFields = computed(() => fields.value.filter((f) => f.group === group.value))
const channel = computed(() => CHANNEL[group.value])

const redetecting = ref(false)

/** 重新探测 ffmpeg。装完 ffmpeg 不想重启应用，这个按钮就是为那种情形留的。 */
async function redetect() {
  if (redetecting.value) return
  redetecting.value = true
  const info = await attempt(() => SystemService.RedetectFfmpeg(draft.value.ffmpeg_path ?? ''))
  redetecting.value = false
  if (!info) return
  ffmpeg.value = info
  toast(info.found ? `已检出 FFmpeg ${info.version || ''}`.trim() : '仍未检出 FFmpeg', info.found ? 'ok' : 'err')
}

// 开发构建没有注入时间戳，后端给的是 unknown；原样摊出来像是出了错。
const buildTime = computed(() => {
  const t = appInfo.value?.buildTime ?? ''
  return !t || t === 'unknown' ? '开发构建' : t
})

/** 探测来源：区分「用户指定」与「自动找到」，排查路径问题时这一条最省事。 */
const SOURCE_CN: Record<string, string> = {
  configured: '应用设置中指定',
  path: '从 PATH 找到',
  wellknown: '从常见安装位置找到',
}

/** 某组是否有未保存改动——用于分组标签上的圆点与顶栏计数。 */
function dirtyIn(g: string): boolean {
  return fields.value.some((f) => f.group === g && isDirty(f.key))
}
function isDirty(key: string): boolean {
  const orig = view.value?.values?.[key] ?? ''
  return (draft.value[key] ?? '') !== orig
}
const dirtyGroups = computed(() => groups.value.filter(dirtyIn))

/** showWhen：某字段仅在其他字段取特定值时出现（如 Seedream 专属项）。 */
function visible(f: Field): boolean {
  if (!f.showWhen) return true
  return Object.entries(f.showWhen).every(([k, allowed]) =>
    (allowed ?? []).includes(draft.value[k] ?? ''),
  )
}

async function load() {
  const v = await attempt(() => ConfigService.Load())
  if (!v) return
  view.value = v
  draft.value = flatten(v.values)
}

async function save() {
  if (busy.value) return
  busy.value = true
  // 只提交改动过的键。密钥字段留空表示"保持原值"，因此未改的掩码绝不能回传。
  const kv: Record<string, string> = {}
  for (const f of fields.value) {
    if (isDirty(f.key)) kv[f.key] = draft.value[f.key] ?? ''
  }
  const r = await attempt(() => ConfigService.Save(kv))
  busy.value = false
  if (!r) return
  toast('已保存，即时生效', 'ok')
  results.value = {}
  // 「基础」组改了画幅画风时长，新建对话框要立刻用上，不能等下次启动
  await refreshStoryDefaults()
  await load()
}

function reset() {
  draft.value = flatten(view.value?.values)
}

async function clearSecret(key: string) {
  const r = await attempt(() => ConfigService.ClearSecret(key))
  if (r === null) return
  toast('已清除该凭据', 'ok')
  await load()
}

async function test() {
  const ch = channel.value
  if (!ch || testing.value) return
  testing.value = ch
  const r = await attempt(() => ConfigService.Test(ch))
  testing.value = ''
  if (r) results.value[ch] = r
}

function toneOf(g: string): Tone {
  if (g === ABOUT) return 'idle'
  const ch = CHANNEL[g]
  if (!ch || !ready.value) return 'idle'
  return ready.value[ch] ? 'ok' : 'err'
}

onMounted(load)
</script>

<template>
  <div class="wrap">
    <header class="head">
      <h1>应用设置</h1>
      <div class="head-ops">
        <span v-if="dirtyGroups.length" class="badge warn">{{ dirtyGroups.length }} 组未保存</span>
        <button class="ghost" :disabled="!dirtyGroups.length" @click="reset">放弃更改</button>
        <button class="primary" :disabled="!dirtyGroups.length || busy" @click="save">保存</button>
      </div>
    </header>

    <div class="body">
      <nav class="tabs">
        <button
          v-for="g in groups" :key="g"
          class="tab" :class="{ active: group === g }"
          @click="group = g"
        >
          <StatusDot :tone="toneOf(g)" />
          <span>{{ g }}</span>
          <i v-if="dirtyIn(g)" class="dirty" />
        </button>
      </nav>

      <section v-if="group === ABOUT" class="card panel">
        <div class="panel-head">
          <h3>关于</h3>
        </div>

        <dl class="about">
          <dt>应用</dt>
          <dd>话本工厂 <span class="mono">{{ appInfo?.version || '—' }}</span> · Wails 3</dd>

          <dt>构建时间</dt>
          <dd class="mono">{{ buildTime }}</dd>

          <dt>运行平台</dt>
          <dd class="mono">{{ appInfo ? `${appInfo.os}/${appInfo.arch}` : '—' }}</dd>

          <dt>数据目录</dt>
          <dd class="path mono">{{ appInfo?.dataDir || '—' }}</dd>
        </dl>

        <div class="about-head">
          <h4>FFmpeg</h4>
          <span class="badge" :class="ffmpeg?.found ? 'ok' : 'err'">
            {{ ffmpeg?.found ? '就绪' : '未就绪' }}
          </span>
        </div>

        <dl v-if="ffmpeg?.found" class="about">
          <dt>版本</dt>
          <dd class="mono">{{ ffmpeg.version || '—' }}</dd>

          <dt>可执行文件</dt>
          <dd class="path mono">{{ ffmpeg.ffmpegPath }}</dd>

          <dt>探测方式</dt>
          <dd>{{ SOURCE_CN[ffmpeg.source] ?? ffmpeg.source }}</dd>

          <dt>视频编码器</dt>
          <dd class="mono">{{ ffmpeg.videoEncoder || '无可用编码器' }}</dd>
        </dl>
        <p v-else class="note miss">{{ ffmpeg?.hint || '未检出 FFmpeg，成片导出将不可用。' }}</p>

        <div class="panel-ops">
          <p class="note hint">改动「合成」组的 FFmpeg 路径后，保存并在此重新探测</p>
          <div class="spacer" />
          <button class="ghost" :disabled="redetecting" @click="redetect">
            {{ redetecting ? '探测中…' : '重新探测' }}
          </button>
        </div>
      </section>

      <section v-else class="card panel">
        <!-- 标题永远给：就绪徽标只对有探针的通道有意义，标题对哪一组都有意义。
             原先整块挂在 ready && channel 上，「资源」组于是连名字都没有。 -->
        <div class="panel-head">
          <h3>{{ group }}</h3>
          <span v-if="ready && channel" class="badge" :class="ready[channel] ? 'ok' : 'err'">
            {{ ready[channel] ? '就绪' : '未就绪' }}
          </span>
        </div>

        <div class="fields">
          <template v-for="f in groupFields" :key="f.key">
            <label v-if="visible(f)" class="field" :class="{ wide: f.type === 'secret' }">
              <span>{{ f.label }}</span>

              <select v-if="f.type === 'select'" v-model="draft[f.key]">
                <option v-for="(o, i) in f.options ?? []" :key="o" :value="o">
                  {{ f.optionLabels?.[i] || o }}
                </option>
              </select>

              <input
                v-else-if="f.type === 'secret'"
                v-model="draft[f.key]"
                class="mono"
                :placeholder="view?.values?.[f.key] || '未配置'"
              />

              <!-- 不能用 v-model：Vue 3 对 type="number" 会自动套上 .number 修饰符，
                   draft 里存进的是数字，而 draft 与后端 Save 的契约都是字符串。
                   结果保存时报 "cannot unmarshal number into Go value of type string"，
                   且 isDirty 拿 2 跟 "2" 比，该组永远显示未保存。 -->
              <input
                v-else-if="f.type === 'int'"
                :value="draft[f.key]"
                type="number" :min="f.min" :max="f.max"
                @input="draft[f.key] = ($event.target as HTMLInputElement).value"
              />

              <input v-else v-model="draft[f.key]" :class="{ mono: f.key.includes('url') || f.key.includes('path') }" />

              <div class="under">
                <small v-if="f.help" class="note">{{ f.help }}</small>
                <a
                  v-if="f.type === 'secret' && view?.values?.[f.key]"
                  class="clear" @click.prevent="clearSecret(f.key)"
                >清除</a>
              </div>
            </label>
          </template>
        </div>

        <div v-if="results[channel]" class="result" :class="results[channel].ok ? 'ok' : 'err'">
          <StatusDot :tone="results[channel].ok ? 'ok' : 'err'" />
          <span>{{ results[channel].message }}</span>
        </div>

        <!-- 「资源」组没有对应通道，test() 会在第一行就 return：
             留着按钮就是个点了没反应的死键，那句「不产生计费」也只是碰巧说对。 -->
        <div v-if="channel" class="panel-ops">
          <p v-if="channel !== 'compose'" class="note hint">连通性检测不产生计费</p>
          <div class="spacer" />
          <button class="ghost" :disabled="!!testing" @click="test">
            {{ testing === channel ? '检测中…' : '测试连通性' }}
          </button>
        </div>
      </section>
    </div>
  </div>
</template>

<style scoped>
.wrap { padding: 22px 32px 40px; }
.head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 26px; }
.head-ops { display: flex; align-items: center; gap: 10px; }

.body { display: grid; grid-template-columns: 200px 1fr; gap: 24px; align-items: start; }

.tabs { display: flex; flex-direction: column; gap: 2px; }
.tab {
  display: flex; align-items: center; gap: 9px;
  height: 44px; padding: 0 12px; width: 100%;
  background: transparent; border: none; border-left: 3px solid transparent;
  border-radius: var(--r-ctl); color: var(--fg-2); font-size: 14px;
  justify-content: flex-start;
}
.tab:hover { background: var(--card-hi); }
.tab.active { background: var(--card-hi); border-left-color: var(--accent); color: var(--fg); }
.dirty { width: 6px; height: 6px; border-radius: 50%; background: var(--warn); margin-left: auto; }

.panel { padding: 22px 24px 18px; }
.panel-head { display: flex; align-items: center; gap: 12px; margin-bottom: 18px; }

/* 定义列表：左列固定宽，右列自适应，路径这类长值单独允许折行 */
.about { display: grid; grid-template-columns: 96px 1fr; gap: 10px 16px; margin: 0; font-size: 13px; }
.about dt { color: var(--fg-2); }
.about dd { margin: 0; }
.about dd.path { word-break: break-all; line-height: 1.6; }
.about-head { display: flex; align-items: center; gap: 12px; margin: 24px 0 14px; }
.about-head h4 { margin: 0; font-size: 14px; }
.miss { margin: 0; line-height: 1.7; }

.fields { display: grid; grid-template-columns: 1fr 1fr; gap: 18px 20px; }
.field.wide { grid-column: 1 / -1; }
.under { display: flex; align-items: baseline; gap: 12px; margin-top: 6px; min-height: 16px; }
.under .note { flex: 1; line-height: 1.6; }
.clear { color: var(--accent); font-size: 12px; cursor: pointer; flex: none; }
.clear:hover { color: var(--accent-hi); }

.result {
  display: flex; align-items: flex-start; gap: 9px;
  margin-top: 20px; padding: 11px 13px; border-radius: var(--r-btn);
  font-size: 13px; line-height: 1.6;
}
.result .dot { margin-top: 6px; }
.result.ok { background: var(--ok-bg); border: 1px solid var(--ok-line); color: var(--ok); }
.result.err { background: var(--err-bg); border: 1px solid var(--err-line); color: var(--err); }

.panel-ops {
  display: flex; align-items: center; gap: 10px;
  margin-top: 22px; padding-top: 16px; border-top: 1px solid var(--line);
}
.spacer { flex: 1; }
.hint { margin: 0; }
</style>
