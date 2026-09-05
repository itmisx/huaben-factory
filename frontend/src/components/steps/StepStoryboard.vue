<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { StoryService } from '../../../bindings/huaben-factory/internal/services'
import type { VoiceInfo } from '../../../bindings/huaben-factory/internal/provider/tts/models'
import { attempt } from '../../lib/store'
import { story, artifactURL } from '../../lib/workbench'
import { seconds } from '../../lib/format'

// 角色与分镜同为剧本分镜这一步的产出，本就该在同一页。
// 但把角色表横在分镜上方会把这一屏挤满，所以改为左栏切页签：
// 「分镜 / 角色」共用同一套「清单 + 详情」骨架，右栏跟着选中项走。
// 角色在前：先认识角色，再看分镜——分镜的提示词里复用着角色的形象锚点，
// 反过来读会先撞上一串不知所指的英文描述。
type Tab = 'chars' | 'panels'
const tab = ref<Tab>('chars')

const panels = computed(() => story.value?.storyboard?.panels ?? [])
const characters = computed(() => story.value?.storyboard?.characters ?? [])

const panelSel = ref(0)
const charSel = ref(0)
const currentPanel = computed(() => panels.value[panelSel.value])
const currentChar = computed(() => characters.value[charSel.value])

// 换故事时把选中项归零，否则会停在上一条故事的下标上
watch(() => story.value?.storyId, () => {
  tab.value = 'chars'
  panelSel.value = 0
  charSel.value = 0
})

const lineCount = computed(() =>
  panels.value.reduce((n, p) => n + (p.lines?.length ?? 0), 0),
)

function speakerName(id: string): string {
  if (id === 'narrator') return '旁白'
  return characters.value.find((c) => c.id === id)?.name ?? id
}

/**
 * 「出场」以形象锚点是否被复用为准，而非谁在说话。
 *
 * 编剧被要求：凡出场角色，其 appearance_en 必须在该格 visual_prompt_en 中
 * 逐字复用。因此提示词里有没有它，才是出场的定义——只按台词的 speaker 统计，
 * 会漏掉只入画不说话的角色（实测就有：整篇旁白，角色一句台词也没有）。
 */
function castOf(p: { visual_prompt_en?: string; lines?: { speaker: string }[] | null }) {
  const prompt = p.visual_prompt_en ?? ''
  const byPrompt = characters.value.filter(
    (c) => c.appearance_en && prompt.includes(c.appearance_en))
  const ids = new Set(byPrompt.map((c) => c.id))
  // 有台词但形象未复用的，也算出场——那是编剧漏写，不该在 UI 上被隐藏
  for (const l of p.lines ?? []) {
    if (l.speaker !== 'narrator') ids.add(l.speaker)
  }
  return [...ids].map((id) => ({ id, name: speakerName(id) }))
}

/** 从分镜详情跳到某个角色：绘图提示词逐字复用了它的 appearance_en，需要能就近查证。 */
function gotoChar(id: string) {
  const i = characters.value.findIndex((c) => c.id === id)
  if (i < 0) return
  charSel.value = i
  tab.value = 'chars'
}

function appearsIn(id: string): string[] {
  return panels.value
    .filter((p) => castOf(p).some((c) => c.id === id))
    .map((p) => p.panel_id)
}

/** 本格台词总字数。目标时长按每秒 4–5 字反推，字数是审稿时最直接的标尺。 */
function charCount(p: { lines?: { text: string }[] | null }): number {
  return (p.lines ?? []).reduce((n, l) => n + [...l.text].length, 0)
}

// 音色目录：角色页显示音色名而非裸 ID——「zh_male_ruyaqingnian_uranus_bigtts」
// 对人不构成信息，「儒雅青年 · 男 · 青年」才是。
const voices = ref<VoiceInfo[]>([])
onMounted(async () => {
  voices.value = (await attempt(() => StoryService.Voices())) ?? []
})

function voiceLabel(id?: string): string {
  if (!id) return ''
  const v = voices.value.find((x) => x.id === id)
  return v ? `${v.name} · ${v.gender} · ${v.age}` : id
}

/** 只取音色名，给列表用——列表窄，塞不下性别年龄。 */
function voiceName(id?: string): string {
  if (!id) return ''
  return voices.value.find((x) => x.id === id)?.name ?? id
}

/** 手动改音色。写回故事板，后续配音即按它合成。 */
async function onVoice(charID: string, e: Event) {
  const s = story.value
  if (!s) return
  const id = (e.target as HTMLSelectElement).value
  const r = await attempt(() => StoryService.SetCharacterVoice(s.projectId, s.storyId, charID, id))
  if (r === null) return
  const c = characters.value.find((x) => x.id === charID)
  if (c) c.voice_id = id
}

function charLines(id: string): number {
  return panels.value.reduce(
    (n, p) => n + (p.lines ?? []).filter((l) => l.speaker === id).length, 0)
}
</script>

<template>
  <div v-if="!panels.length" class="card empty">
    <h3>尚无分镜</h3>
    <p class="sub">点击右上「运行到本步」，由编剧依故事简述产出角色表与分镜。</p>
  </div>

  <section v-else class="card sheet">
    <div class="split">
      <!-- 左：可切换的清单 -->
      <div class="list-col">
        <div class="tabs">
          <button class="tab" :class="{ on: tab === 'chars' }" @click="tab = 'chars'">
            角色<span class="n mono">{{ characters.length }}</span>
          </button>
          <button class="tab" :class="{ on: tab === 'panels' }" @click="tab = 'panels'">
            分镜<span class="n mono">{{ panels.length }}</span>
          </button>
        </div>
        <p class="note meta">
          {{ tab === 'panels'
            ? `共 ${panels.length} 格 · ${lineCount} 句 · 目标 ${story?.storyboard?.duration_target_s} 秒`
            : '编剧依故事简述生成，形象描述逐字复用进各格提示词' }}
        </p>

        <ul v-if="tab === 'panels'" class="items">
          <li
            v-for="(p, i) in panels" :key="p.panel_id"
            :class="{ active: i === panelSel }" @click="panelSel = i"
          >
            <div class="pid mono">{{ p.panel_id }}</div>
            <div class="name">{{ p.scene }}</div>
            <div class="note mono">{{ p.lines?.length ?? 0 }} 句</div>
          </li>
        </ul>

        <ul v-else class="items">
          <li
            v-for="(c, i) in characters" :key="c.id"
            :class="{ active: i === charSel }" @click="charSel = i"
          >
            <div class="pid mono">{{ c.id }}</div>
            <div class="name">{{ c.name }}</div>
            <div class="note">{{ voiceName(c.voice_id) || '待配音色' }}</div>
          </li>
          <li v-if="!characters.length" class="hint note">本篇全为旁白，无出场角色</li>
        </ul>
      </div>

      <!-- 右：随选中项变化的详情 -->
      <div v-if="tab === 'panels' && currentPanel" class="detail sub-card">
        <h3 class="mono">{{ currentPanel.panel_id }} · {{ currentPanel.scene }}</h3>
        <!-- 审剧本时关心的是这一格「几句、多少字、够不够时长」。
             随机种子与画幅曾摆在这里：前者只在出图后才有值，且出图页的卡片与
             重绘弹层里都已呈现；后者是故事级的常量，逐格重复一遍没有意义。 -->
        <p class="meta-line note">
          <span class="mono">{{ currentPanel.lines?.length ?? 0 }}</span> 句 ·
          约 <span class="mono">{{ charCount(currentPanel) }}</span> 字
          <template v-if="currentPanel.show_duration_s != null">
            · <span class="mono">{{ seconds(currentPanel.show_duration_s) }}</span>
          </template>
        </p>

        <div v-if="castOf(currentPanel).length" class="cast">
          <span class="note">出场角色</span>
          <button
            v-for="c in castOf(currentPanel)" :key="c.id"
            class="badge err chip-btn" @click="gotoChar(c.id)"
          >{{ c.name }}</button>
          <span class="note">点击查看形象</span>
        </div>

        <label class="field mt">
          <span>画面描述</span>
          <textarea :value="currentPanel.scene_desc_cn" rows="3" readonly />
        </label>

        <label class="field mt">
          <span>绘图提示词</span>
          <textarea class="mono" :value="currentPanel.visual_prompt_en" rows="4" readonly />
        </label>

        <div class="field mt">
          <span>台词</span>
          <div class="lines">
            <div v-for="(l, i) in currentPanel.lines ?? []" :key="i" class="line">
              <span class="badge" :class="l.speaker === 'narrator' ? 'idle' : 'err'">
                {{ speakerName(l.speaker) }}
              </span>
              <p>{{ l.text }}</p>
            </div>
          </div>
        </div>
      </div>

      <div v-else-if="tab === 'chars' && currentChar" class="detail sub-card">
        <div class="char-head">
          <div class="portrait">
            <!-- 定妆图：首次出场时生成，后续各格以它为参考图（FR-3.3） -->
            <img v-if="currentChar.image_ref" :src="artifactURL(currentChar.image_ref)" :alt="currentChar.name" />
            <div v-else class="blank note">尚无定妆图</div>
          </div>
          <div class="char-meta">
            <h3>{{ currentChar.name }}</h3>
            <p class="note mono">{{ currentChar.id }}</p>
            <p class="note">出场 {{ appearsIn(currentChar.id).length }} 格 · {{ charLines(currentChar.id) }} 句</p>
          </div>
        </div>

        <label class="field mt">
          <span>音色（依择音线索自动匹配，每个角色一把，可改）</span>
          <select :value="currentChar.voice_id || ''" @change="onVoice(currentChar.id, $event)">
            <option value="">用默认音色（与旁白同声）</option>
            <option v-for="v in voices" :key="v.id" :value="v.id">
              {{ v.name }} · {{ v.gender }} · {{ v.age }} · {{ (v.traits ?? []).join(' ') }}
            </option>
          </select>
        </label>

        <div v-if="currentChar.gender || currentChar.persona" class="hints mt">
          <span class="note">择音线索</span>
          <span v-if="currentChar.gender" class="chip">{{ currentChar.gender }}</span>
          <span v-if="currentChar.age" class="chip">{{ currentChar.age }}</span>
          <span v-if="currentChar.persona" class="chip">{{ currentChar.persona }}</span>
        </div>

        <label class="field mt">
          <span>形象描述</span>
          <textarea :value="currentChar.appearance_cn" rows="3" readonly />
        </label>

        <label class="field mt">
          <span>形象锚点（逐字复用进各格提示词，改动等同于改动全部相关分镜）</span>
          <textarea class="mono" :value="currentChar.appearance_en" rows="3" readonly />
        </label>

        <div class="field mt">
          <span>出场分镜</span>
          <div class="chips">
            <span v-for="pid in appearsIn(currentChar.id)" :key="pid" class="chip mono">{{ pid }}</span>
          </div>
        </div>
      </div>

      <div v-else class="detail sub-card blank-detail note">
        选择左侧任一项查看详情
      </div>
    </div>
  </section>
</template>

<style scoped>
.empty { text-align: center; padding: 56px 20px; }
.empty .sub { margin-top: 8px; }

.sheet { flex: 1; min-height: 0; display: flex; flex-direction: column; }
/* grid 行默认按内容撑高，须显式 minmax(0,1fr) 才允许子项内部滚动 */
.split {
  display: grid; grid-template-columns: 300px 1fr; grid-template-rows: minmax(0, 1fr);
  gap: 16px; flex: 1; min-height: 0;
}

.list-col { display: flex; flex-direction: column; min-height: 0; }
.tabs { display: flex; gap: 4px; border-bottom: 1px solid var(--line); }
.tab {
  display: flex; align-items: center; gap: 7px;
  height: 34px; padding: 0 12px; background: transparent; border: none;
  border-bottom: 2px solid transparent; border-radius: 0;
  color: var(--fg-2); font-size: 13px;
}
.tab:hover { background: transparent; color: var(--fg); }
.tab.on { color: var(--fg); border-bottom-color: var(--accent); font-weight: 500; }
.tab .n { font-size: 11px; color: var(--fg-3); }
.meta { margin: 10px 0 8px; }

.items { list-style: none; margin: 0; padding: 0; overflow-y: auto; min-height: 0; flex: 1; }
.items li {
  display: grid; grid-template-columns: 1fr auto; gap: 2px 8px;
  padding: 10px 12px; border-radius: var(--r-btn); cursor: pointer;
  border-left: 3px solid transparent;
}
.items li:hover { background: var(--card-hi); }
.items li.active { background: var(--card-hi); border-left-color: var(--accent); }
.items li.hint { cursor: default; }
.items li.hint:hover { background: transparent; }
.pid { font-size: 11px; color: var(--fg-3); }
.items li.active .pid { color: var(--accent); }
.name { grid-column: 1; font-size: 13px; }
.items li > .note { grid-row: 2; grid-column: 2; }

.sub-card {
  background: var(--surface); border: 1px solid var(--line);
  border-radius: var(--r-btn); padding: 16px 18px;
}
.detail { overflow-y: auto; min-height: 0; }
.blank-detail { display: grid; place-items: center; }

.cast { display: flex; align-items: center; gap: 8px; margin-top: 14px; flex-wrap: wrap; }
.chip-btn { height: 22px; padding: 0 9px; cursor: pointer; }
.chip-btn:hover { background: var(--accent); color: #fff; border-color: transparent; }

.char-head { display: flex; gap: 16px; align-items: flex-start; }
.portrait {
  width: 116px; height: 116px; flex: none; border-radius: var(--r-btn);
  background: var(--input); border: 1px solid var(--line);
  display: grid; place-items: center; overflow: hidden;
}
.portrait img { width: 100%; height: 100%; object-fit: contain; }
.blank { text-align: center; padding: 0 10px; line-height: 1.6; }
.char-meta { display: flex; flex-direction: column; gap: 5px; align-items: flex-start; }
.char-meta p { margin: 0; }

.meta-line { margin: 6px 0 0; }
.mt { margin-top: 14px; }
.field > span { display: block; font-size: 12px; color: var(--fg-2); margin-bottom: 6px; }

.lines { display: flex; flex-direction: column; gap: 8px; }
.line {
  display: flex; gap: 12px; align-items: flex-start;
  background: var(--input); border: 1px solid var(--line);
  border-radius: var(--r-btn); padding: 10px 12px;
}
.line .badge { flex: none; }
.line p { margin: 1px 0 0; font-size: 13px; line-height: 1.6; }

.hints { display: flex; align-items: center; gap: 7px; flex-wrap: wrap; }
.chips { display: flex; gap: 5px; flex-wrap: wrap; }
.chip {
  font-size: 11px; color: var(--fg-3);
  border: 1px solid var(--line); border-radius: var(--r-ctl); padding: 3px 8px;
}
</style>
