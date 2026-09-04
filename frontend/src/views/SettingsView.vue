<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import StatusDot from '../components/StatusDot.vue'
import { ConfigService } from '../../bindings/huaben-factory/internal/services'
import type { SettingsView, TestResult } from '../../bindings/huaben-factory/internal/services/models'
import type { Field } from '../../bindings/huaben-factory/internal/config/models'
import type { Ready } from '../../bindings/huaben-factory/internal/orchestr/models'
import type { Tone } from '../lib/format'
import { attempt, toast } from '../lib/store'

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
const groups = computed(() => [...new Set(fields.value.map((f) => f.group))])
const ready = computed<Ready | null>(() => view.value?.ready ?? null)

// 组 → 通道，用于把就绪度与自检按钮挂到对应分组上
const CHANNEL: Record<string, keyof Ready> = {
  文本: 'text', 图像: 'image', 语音: 'tts', 合成: 'compose',
}

const groupFields = computed(() => fields.value.filter((f) => f.group === group.value))
const channel = computed(() => CHANNEL[group.value])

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
  const ch = CHANNEL[g]
  if (!ch || !ready.value) return 'idle'
  return ready.value[ch] ? 'ok' : 'err'
}

onMounted(load)
</script>

<template>
  <div class="wrap">
    <header class="head">
      <div>
        <h1>偏好设置</h1>
        <p class="sub">保存即生效，无需重启；密钥写入{{ view?.secretStorage === 'keyring' ? '系统钥匙串' : '本地文件' }}，界面仅掩码回显</p>
      </div>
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
        <p class="note tip">· 表示该组有未保存改动。切换分组不丢弃改动，「保存」一次提交全部。</p>
      </nav>

      <section class="card panel">
        <div v-if="ready && channel" class="panel-head">
          <h3>{{ group }}</h3>
          <span class="badge" :class="ready[channel] ? 'ok' : 'err'">
            {{ ready[channel] ? '就绪' : '未就绪' }}
          </span>
        </div>

        <div class="fields">
          <template v-for="f in groupFields" :key="f.key">
            <label v-if="visible(f)" class="field" :class="{ wide: f.type === 'secret' }">
              <span>{{ f.label }}</span>

              <select v-if="f.type === 'select'" v-model="draft[f.key]">
                <option v-for="o in f.options ?? []" :key="o" :value="o">{{ o }}</option>
              </select>

              <input
                v-else-if="f.type === 'secret'"
                v-model="draft[f.key]"
                class="mono"
                :placeholder="view?.values?.[f.key] || '未配置'"
              />

              <input
                v-else-if="f.type === 'int'"
                v-model="draft[f.key]"
                type="number" :min="f.min" :max="f.max"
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

        <div class="panel-ops">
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
.head { display: flex; align-items: flex-start; justify-content: space-between; margin-bottom: 26px; }
.head .sub { margin: 6px 0 0; }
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
.tip { margin: 14px 0 0; padding: 0 12px; line-height: 1.7; }

.panel { padding: 22px 24px 18px; }
.panel-head { display: flex; align-items: center; gap: 12px; margin-bottom: 18px; }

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
