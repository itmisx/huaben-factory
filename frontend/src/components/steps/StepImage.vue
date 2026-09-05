<script setup lang="ts">
import { computed, ref } from 'vue'
import Modal from '../Modal.vue'
import StatusDot from '../StatusDot.vue'
import { StoryService } from '../../../bindings/huaben-factory/internal/services'
import type { Panel } from '../../../bindings/huaben-factory/internal/model/models'
import type { Tone } from '../../lib/format'
import { attempt, toast } from '../../lib/store'
import { story, panelState, panelImage, panelRev, panelAttempt, artifactURL } from '../../lib/workbench'

const panels = computed(() => story.value?.storyboard?.panels ?? [])
const regen = ref<Panel | null>(null)
const opt = ref({ promptOverride: '', seed: null as number | null, persist: false })
const busy = ref(false)

/**
 * 单格图片的地址。
 *
 * 优先取事件带回来的路径：故事板要到整个阶段收尾才落盘并回传，只读
 * p.image_file 的话，画完的格子得等全部画完才显示。
 * 版本号在**收到完成事件时**递增，用于打破缓存——重绘后文件名不变、内容已变。
 */
function imgSrc(p: Panel): string {
  const rel = panelImage[p.panel_id] || p.image_file
  if (!rel) return ''
  return `${artifactURL(rel)}?v=${panelRev[p.panel_id] ?? 0}`
}

function hasImage(p: Panel): boolean {
  return !!(panelImage[p.panel_id] || p.image_file)
}

function tone(p: Panel): Tone {
  const s = panelState[p.panel_id]
  if (s === 'running') return 'run'
  if (s === 'failed') return 'err'
  return hasImage(p) ? 'ok' : 'idle'
}

function openRegen(p: Panel) {
  regen.value = p
  opt.value = { promptOverride: p.visual_prompt_en, seed: p.seed ?? null, persist: false }
}

async function submitRegen() {
  const s = story.value
  const p = regen.value
  if (!s || !p || busy.value) return
  busy.value = true
  const r = await attempt(() => StoryService.RegeneratePanel(s.projectId, s.storyId, p.panel_id, {
    promptOverride: opt.value.promptOverride,
    seed: opt.value.seed === null ? null : Number(opt.value.seed),
    persist: opt.value.persist,
  }))
  busy.value = false
  if (r === null) return
  regen.value = null
  // 不在此处打破缓存：这一刻新图还没生成，提前换 URL 等于把旧图重新缓存一遍。
  // 版本号由完成事件递增（见 lib/workbench.ts）。
  toast('已提交重绘', 'ok')
}
</script>

<template>
  <div v-if="!panels.length" class="card empty">
    <h3>尚无分镜</h3>
    <p class="sub">请先完成剧本分镜。</p>
  </div>

  <div v-else class="grid">
    <article v-for="p in panels" :key="p.panel_id" class="card panel">
      <div class="frame">
        <img v-if="hasImage(p)" :src="imgSrc(p)" :alt="p.scene" />
        <div v-else class="placeholder">
          <StatusDot :tone="tone(p)" />
          <span class="note">
            {{ panelState[p.panel_id] !== 'running'
              ? '尚未出图'
              : panelAttempt[p.panel_id]
                ? `退避重试中（第 ${panelAttempt[p.panel_id]} 次）`
                : '绘制中' }}
          </span>
        </div>
      </div>
      <div class="meta">
        <div class="line1">
          <span class="mono pid">{{ p.panel_id }}</span>
          <StatusDot :tone="tone(p)" />
          <span class="scene">{{ p.scene }}</span>
        </div>
        <div class="line2">
          <span class="note mono">seed {{ p.seed ?? '—' }}</span>
          <div class="spacer" />
          <button class="ghost sm" :disabled="story?.running" @click="openRegen(p)">重绘</button>
        </div>
      </div>
    </article>
  </div>

  <Modal v-if="regen" :title="`重绘 ${regen.panel_id}`" wide @close="regen = null">
    <label class="field">
      <span>绘图提示词</span>
      <textarea v-model="opt.promptOverride" class="mono" rows="5" />
    </label>
    <div class="pair mt">
      <label class="field">
        <span>随机种子（留空则随机）</span>
        <input v-model.number="opt.seed" type="number" class="mono" />
      </label>
      <label class="field check">
        <input v-model="opt.persist" type="checkbox" />
        <span>写回故事板</span>
      </label>
    </div>
    <p class="note mt-s">不写回时改动仅对本次重绘生效，故事板保持原样。</p>

    <template #actions>
      <button class="ghost" @click="regen = null">取消</button>
      <button class="primary" :disabled="busy" @click="submitRegen">重绘</button>
    </template>
  </Modal>
</template>

<style scoped>
.empty { text-align: center; padding: 56px 20px; }
.grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(260px, 1fr)); gap: 14px; }
.panel { padding: 0; overflow: hidden; }
.frame {
  aspect-ratio: 16 / 9; background: var(--input);
  display: grid; place-items: center; border-bottom: 1px solid var(--line);
}
.frame img { width: 100%; height: 100%; object-fit: contain; display: block; }
.placeholder { display: flex; align-items: center; gap: 8px; }

.meta { padding: 11px 13px; }
.line1 { display: flex; align-items: center; gap: 8px; }
.pid { font-size: 11px; color: var(--fg-3); }
.scene { font-size: 13px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.line2 { display: flex; align-items: center; gap: 8px; margin-top: 9px; }
.spacer { flex: 1; }

.pair { display: grid; grid-template-columns: 1fr auto; gap: 16px; align-items: end; }
.check { display: flex; align-items: center; gap: 8px; height: 38px; }
.check input { width: auto; height: auto; }
.check span { margin: 0; font-size: 13px; color: var(--fg); }
.mt { margin-top: 14px; } .mt-s { margin-top: 8px; }
</style>
