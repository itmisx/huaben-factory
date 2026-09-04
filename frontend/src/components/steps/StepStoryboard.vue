<script setup lang="ts">
import { computed, ref } from 'vue'
import { story } from '../../lib/workbench'
import { seconds } from '../../lib/format'

// 角色与分镜各占一行卡片，内部再嵌子卡片——两类对象混排会让层级读不出来。
const panels = computed(() => story.value?.storyboard?.panels ?? [])
const characters = computed(() => story.value?.storyboard?.characters ?? [])
const sel = ref(0)
const current = computed(() => panels.value[sel.value])

const lineCount = computed(() =>
  panels.value.reduce((n, p) => n + (p.lines?.length ?? 0), 0),
)

function speakerName(id: string): string {
  if (id === 'narrator') return '旁白'
  return characters.value.find((c) => c.id === id)?.name ?? id
}
</script>

<template>
  <div v-if="!panels.length" class="card empty">
    <h3>尚无分镜</h3>
    <p class="sub">点击右上「运行到本步」，由编剧依命题产出角色表与分镜。</p>
  </div>

  <div v-else class="col">
    <section class="card">
      <div class="card-head">
        <h3>角色表</h3>
        <span class="note">编剧依命题生成，可改名称与形象</span>
        <div class="spacer" />
        <span class="note">改形象将同步各格提示词</span>
      </div>
      <div class="chars">
        <article v-for="c in characters" :key="c.id" class="sub-card">
          <div class="char-head">
            <span class="badge idle">{{ c.name }}</span>
          </div>
          <p class="sub cn">{{ c.appearance_cn || '—' }}</p>
          <p class="note mono en">{{ c.appearance_en }}</p>
        </article>
        <p v-if="!characters.length" class="note">本篇无角色，全部为旁白。</p>
      </div>
    </section>

    <section class="card grow">
      <div class="card-head">
        <h3>分镜</h3>
        <span class="note">共 {{ panels.length }} 格 · {{ lineCount }} 句 · 目标 {{ story?.storyboard?.duration_target_s }} 秒</span>
      </div>

      <div class="split">
        <ul class="plist">
          <li
            v-for="(p, i) in panels" :key="p.panel_id"
            :class="{ active: i === sel }" @click="sel = i"
          >
            <div class="pid mono">{{ p.panel_id }}</div>
            <div class="scene">{{ p.scene }}</div>
            <div class="note mono">{{ p.lines?.length ?? 0 }} 句</div>
          </li>
        </ul>

        <div v-if="current" class="detail sub-card">
          <div class="card-head">
            <h3 class="mono">{{ current.panel_id }} · {{ current.scene }}</h3>
          </div>

          <label class="field mt">
            <span>画面描述</span>
            <textarea :value="current.scene_desc_cn" rows="3" readonly />
          </label>

          <label class="field mt">
            <span>绘图提示词</span>
            <textarea class="mono" :value="current.visual_prompt_en" rows="4" readonly />
          </label>

          <div class="triple mt">
            <label class="field">
              <span>随机种子</span>
              <input class="mono" :value="current.seed ?? '—'" readonly />
            </label>
            <label class="field">
              <span>画幅</span>
              <input class="mono" :value="story?.storyboard?.aspect_ratio" readonly />
            </label>
            <label class="field">
              <span>预计时长</span>
              <input class="mono" :value="seconds(current.show_duration_s)" readonly />
            </label>
          </div>

          <div class="field mt">
            <span>台词</span>
            <div class="lines">
              <div v-for="(l, i) in current.lines ?? []" :key="i" class="line">
                <span class="badge" :class="l.speaker === 'narrator' ? 'idle' : 'err'">
                  {{ speakerName(l.speaker) }}
                </span>
                <p>{{ l.text }}</p>
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>
  </div>
</template>

<style scoped>
.col { display: flex; flex-direction: column; gap: 16px; flex: 1; min-height: 0; }
.empty { text-align: center; padding: 56px 20px; }
.empty .sub { margin-top: 8px; }

.card-head { display: flex; align-items: baseline; gap: 12px; }
.spacer { flex: 1; }

.chars { display: flex; gap: 12px; margin-top: 14px; flex-wrap: wrap; }
.sub-card {
  background: var(--surface); border: 1px solid var(--line);
  border-radius: var(--r-btn); padding: 14px 16px;
}
.chars .sub-card { flex: 1 1 260px; min-width: 240px; }
.cn { margin: 10px 0 0; }
.en { margin: 6px 0 0; line-height: 1.6; }

.grow { flex: 1; min-height: 0; display: flex; flex-direction: column; }
/* grid 行默认按内容撑高，须显式 minmax(0,1fr) 才允许子项内部滚动；
   grid 子项的 min-height 同样要归零，否则它们会顶开行高 */
.split {
  display: grid; grid-template-columns: 280px 1fr; grid-template-rows: minmax(0, 1fr);
  gap: 16px; margin-top: 14px; flex: 1; min-height: 0;
}

.plist { list-style: none; margin: 0; padding: 0; overflow-y: auto; min-height: 0; }
.plist li {
  display: grid; grid-template-columns: 1fr auto; gap: 2px 8px;
  padding: 10px 12px; border-radius: var(--r-btn); cursor: pointer;
  border-left: 3px solid transparent;
}
.plist li:hover { background: var(--card-hi); }
.plist li.active { background: var(--card-hi); border-left-color: var(--accent); }
.pid { font-size: 11px; color: var(--fg-3); }
.plist li.active .pid { color: var(--accent); }
.scene { grid-column: 1; font-size: 13px; }
.plist li > .note { grid-row: 2; grid-column: 2; }

.detail { overflow-y: auto; min-height: 0; }
.triple { display: grid; grid-template-columns: 1fr 1fr 1fr; gap: 12px; }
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
</style>
