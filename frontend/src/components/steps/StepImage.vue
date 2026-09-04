<script setup lang="ts">
import { computed, ref } from 'vue'
import Modal from '../Modal.vue'
import StatusDot from '../StatusDot.vue'
import { StoryService } from '../../../bindings/huaben-factory/internal/services'
import type { Panel } from '../../../bindings/huaben-factory/internal/model/models'
import type { Tone } from '../../lib/format'
import { attempt, toast } from '../../lib/store'
import { story, panelState, artifactURL } from '../../lib/workbench'

const panels = computed(() => story.value?.storyboard?.panels ?? [])
const regen = ref<Panel | null>(null)
const opt = ref({ promptOverride: '', seed: null as number | null, persist: false })
const busy = ref(false)

/** 图片文件名不变但内容会变，重绘后靠这个计数器打破 WebView 缓存。 */
const bust = ref(0)

function tone(p: Panel): Tone {
  const s = panelState[p.panel_id]
  if (s === 'running') return 'run'
  if (s === 'failed') return 'err'
  return p.image_file ? 'ok' : 'idle'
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
  bust.value++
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
        <img
          v-if="p.image_file"
          :src="`${artifactURL(p.image_file)}?v=${bust}`"
          :alt="p.scene"
        />
        <div v-else class="placeholder">
          <StatusDot :tone="tone(p)" />
          <span class="note">{{ panelState[p.panel_id] === 'running' ? '绘制中' : '尚未出图' }}</span>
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
