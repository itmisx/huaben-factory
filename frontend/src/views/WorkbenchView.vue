<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import Modal from '../components/Modal.vue'
import StatusBadge from '../components/StatusBadge.vue'
import StatusDot from '../components/StatusDot.vue'
import StepInfo from '../components/steps/StepInfo.vue'
import StepStoryboard from '../components/steps/StepStoryboard.vue'
import StepImage from '../components/steps/StepImage.vue'
import StepAudio from '../components/steps/StepAudio.vue'
import StepTiming from '../components/steps/StepTiming.vue'
import StepCompose from '../components/steps/StepCompose.vue'
import { ConfigService, StoryService } from '../../bindings/huaben-factory/internal/services'
import type { Ready } from '../../bindings/huaben-factory/internal/orchestr/models'
import { STAGE_LABEL, STAGE_ORDER, stageTone, storyStatus } from '../lib/format'
import { nav, goProjects, goStories, project, attempt, toast } from '../lib/store'
import { story, openStory, detach, boundStory, lastError, composeProgress } from '../lib/workbench'

// 步骤 0 是基本信息——它不是流水线阶段，没有状态，只是同一条导航上的第一站。
const step = ref(0)
const proj = computed(() => project(nav.projectId))
const stages = computed(() => story.value?.stages ?? {})

watch(
  () => [nav.projectId, nav.storyId],
  async ([p, s]) => {
    if (!p || !s) return
    if (boundStory() === s) return
    step.value = 0
    await openStory(p, s)
    // 落在第一个未完成的步骤上，省去每次进来都要自己点
    const fi = story.value?.firstIncomplete
    const i = STAGE_ORDER.indexOf(fi ?? '')
    step.value = i >= 0 ? i + 1 : 1
  },
  { immediate: true },
)
onUnmounted(detach)

const currentStage = computed(() => (step.value === 0 ? '' : STAGE_ORDER[step.value - 1]))
const currentState = computed(() => stages.value[currentStage.value] ?? 'pending')

/** 前置未满足的步骤不可点：与「就绪未做」必须在视觉上分得开。 */
function reachable(i: number): boolean {
  if (i === 0) return true
  return i <= (story.value?.maxReadyStage ?? 0) + 1
}

/**
 * 序号只表达「能不能进」。选中与否不改它的颜色——底部强调条与标题提亮
 * 已经说明了当前在哪一步，序号再变色是第三重编码。执行状态则由名字后面
 * 的状态点承担，两者各管一件事。
 */
function numTone(i: number): string {
  return reachable(i + 1) ? '' : 'dis'
}

/**
 * 是否有运行在途。
 *
 * 不能只看 story.running：那是服务端算好的派生字段，只在 reload() 时刷新，
 * 而 reload() 要等某个阶段跑完才触发——第一个阶段是剧本分镜，要 30–130 秒。
 * 于是点了「运行到成片」后按钮纹丝不动，基本信息页又没有逐项进度可看，
 * 头两分钟界面完全静止，看着就像没反应。
 * 阶段事件其实毫秒级就到了，直接从阶段表推导即可。
 */
const running = computed(() =>
  (story.value?.running ?? false) ||
  Object.values(stages.value).some((st) => st === 'running'))

/** 当前正在跑的阶段名，供非流水线页面也能看到进度。 */
const runningStage = computed(() =>
  STAGE_ORDER.find((n) => stages.value[n] === 'running') ?? '')

// 「运行到成片」会把整条流水线跑完，逐格出图与逐句配音都按量计费，
// 所以先确认；「运行到本步」只跑一步，代价可控，不打断。
const confirming = ref(false)
const ready = ref<Ready | null>(null)

/** 五步都已产出。此时不加 force 的运行会被逐一跳过——什么都不会发生。 */
const allDone = computed(() =>
  STAGE_ORDER.every((n) => {
    const st = stages.value[n]
    return st === 'done' || st === 'skipped'
  }))

/** 本次将要执行的阶段。已全部完成时是「整条重来」，否则从第一个未完成的接着跑。 */
const pendingStages = computed(() => {
  if (allDone.value) return STAGE_ORDER
  const from = STAGE_ORDER.indexOf(story.value?.firstIncomplete ?? '')
  return from >= 0 ? STAGE_ORDER.slice(from) : STAGE_ORDER
})

/** 将跑的阶段里，有哪些通道还没就绪——在花钱之前就说清楚。 */
const CHANNEL_OF: Record<string, keyof Ready> = {
  storyboard: 'text', image: 'image', audio: 'tts', compose: 'compose',
}
const blocked = computed(() => {
  const r = ready.value
  if (!r) return []
  return pendingStages.value.filter((n) => {
    const ch = CHANNEL_OF[n]
    return ch && !r[ch]
  })
})

async function askRun() {
  if (!story.value || running.value) return
  ready.value = (await attempt(() => ConfigService.Load()))?.ready ?? null
  confirming.value = true
}

/**
 * force 的含义是「已产出的也重做」。
 *
 * 不加它，运行器会把已完成的阶段逐一跳过——已成片的故事点「运行到成片」
 * 于是毫无动静，界面还照旧弹「已开始运行」，是个假回执。
 * 凡是用户明确指着某一步或某条故事说「跑」，就该真的跑。
 */
async function run(toEnd: boolean, force = false) {
  const s = story.value
  if (!s || running.value) return
  const stages = toEnd ? [] : [currentStage.value || s.firstIncomplete]
  const r = await attempt(() => StoryService.Run(s.projectId, s.storyId, {
    stages, panels: [], lines: [], force,
  }))
  // attempt 失败时已带可执行动作提示，这里只报成功——
  // 首个阶段要跑几十秒，不给个回执就分不清「开始了」和「没反应」
  if (r !== null) {
    toast(toEnd ? '已开始运行，将跑到成片' : `已开始运行：${STAGE_LABEL[currentStage.value] ?? ''}`, 'ok')
  }
}

/** 「运行到本步」指向的若是已产出的一步，那就是重做——否则点了没反应。 */
function runStep() {
  const st = stages.value[currentStage.value]
  void run(false, st === 'done' || st === 'skipped')
}

async function cancel() {
  const s = story.value
  if (s) await attempt(() => StoryService.Cancel(s.projectId, s.storyId))
}
</script>

<template>
  <div v-if="story" class="wb">
    <header class="top">
      <nav class="crumbs">
        <a @click="goProjects">项目</a><span class="sep">/</span>
        <a @click="goStories(nav.projectId)">{{ proj?.name }}</a><span class="sep">/</span>
        <b>{{ story.title }}</b>
        <StatusBadge v-bind="storyStatus(story.status)" />
      </nav>
      <div class="top-ops">
        <button v-if="running" class="danger" @click="cancel">中止运行</button>
        <template v-else>
          <button :disabled="step === 0" @click="runStep">
            {{ stages[currentStage] === 'done' ? '重跑本步' : '运行到本步' }}
          </button>
          <button class="primary" @click="askRun">
            {{ allDone ? '重新生成' : '运行到成片' }}
          </button>
        </template>
      </div>
    </header>

    <nav class="steps">
      <button class="step" :class="{ active: step === 0 }" @click="step = 0">基本信息</button>
      <button
        v-for="(name, i) in STAGE_ORDER" :key="name"
        class="step"
        :class="{ active: step === i + 1, blocked: !reachable(i + 1) }"
        :disabled="!reachable(i + 1)"
        @click="step = i + 1"
      >
        <span class="num" :class="numTone(i)">{{ ['①','②','③','④','⑤'][i] }}</span>
        <span class="txt">{{ STAGE_LABEL[name] }}</span>
        <!-- 状态点跟在名字之后：先读「第几步·做什么」，再读「跑成什么样」 -->
        <StatusDot :tone="stageTone(stages[name])" />
      </button>
      <p v-if="!reachable(step + 1) && step < 5" class="note gate">
        {{ STAGE_ORDER[step] ? `需先完成${STAGE_LABEL[STAGE_ORDER[step - 1]] ?? '前置步骤'}` : '' }}
      </p>
    </nav>

    <Modal v-if="confirming" :title="allDone ? '重新生成' : '运行到成片'" @close="confirming = false">
      <p v-if="allDone" class="sub">
        本话已产出成片。继续将<b>重做全部步骤并覆盖已有产物</b>：
      </p>
      <p v-else class="sub">将依次执行以下步骤，直到产出成片：</p>
      <ol class="plan">
        <li v-for="n in pendingStages" :key="n">
          <span>{{ STAGE_LABEL[n] }}</span>
          <span v-if="blocked.includes(n)" class="badge err">通道未就绪</span>
        </li>
      </ol>
      <p class="note warn-line">
        剧本、出图、配音均调用在线服务并按量计费；十格上下的一话通常需要数分钟。
      </p>
      <p v-if="blocked.length" class="note err-line">
        未就绪的步骤会失败，其余步骤仍会照常执行。可先去应用设置补齐凭据。
      </p>

      <template #actions>
        <button class="ghost" @click="confirming = false">取消</button>
        <button class="primary" @click="confirming = false; run(true, allDone)">
          {{ allDone ? '重新生成' : '开始运行' }}
        </button>
      </template>
    </Modal>

    <main class="body">
      <StepInfo v-if="step === 0" />
      <StepStoryboard v-else-if="step === 1" />
      <StepImage v-else-if="step === 2" />
      <StepAudio v-else-if="step === 3" />
      <StepTiming v-else-if="step === 4" />
      <StepCompose v-else-if="step === 5" />
    </main>

    <footer class="status">
      <template v-if="step > 0">
        <StatusDot :tone="stageTone(currentState)" />
        <b>{{ STAGE_LABEL[currentStage] }}</b>
        <span class="state">{{ ({
          pending: '未开始', running: '进行中', done: '已完成',
          failed: '失败', skipped: '已跳过',
        } as Record<string,string>)[currentState] }}</span>
        <span v-if="currentStage === 'compose' && running" class="note mono">
          {{ Math.round(composeProgress * 100) }}%
        </span>
        <span v-if="lastError" class="err-text">{{ lastError }}</span>
      </template>
      <template v-else-if="runningStage">
        <StatusDot tone="run" />
        <b>{{ STAGE_LABEL[runningStage] }}</b>
        <span class="state">进行中</span>
      </template>
      <span v-else class="note">基本信息不是流水线阶段，改动保存后即生效</span>
    </footer>
  </div>
</template>

<style scoped>
.wb { display: flex; flex-direction: column; height: 100%; }

.top {
  height: var(--topbar); flex: none;
  display: flex; align-items: center; justify-content: space-between;
  padding: 0 24px; border-bottom: 1px solid var(--line); background: var(--surface);
  /* 系统标题栏没了，顶栏顺带充当拖动区。--wails-draggable 会继承，
     因此面包屑与按钮必须逐个声明 no-drag，否则点它们变成拖窗口。 */
  --wails-draggable: drag;
}
.top a, .top b, .top button, .top .badge { --wails-draggable: no-drag; }
.crumbs { display: flex; align-items: center; gap: 9px; font-size: 14px; }
.crumbs a { color: var(--fg-2); cursor: pointer; }
.crumbs a:hover { color: var(--fg); }
.sep { color: var(--fg-3); }
.top-ops { display: flex; gap: 10px; }

.steps {
  height: 52px; flex: none; display: flex; align-items: center; gap: 4px;
  padding: 0 24px; border-bottom: 1px solid var(--line); background: var(--surface);
}
.step {
  display: flex; align-items: center; gap: 7px;
  height: 100%; padding: 0 14px; background: transparent; border: none;
  border-bottom: 2px solid transparent; border-radius: 0;
  color: var(--fg-2); font-size: 13px;
}
.step:hover:not(:disabled) { color: var(--fg); background: transparent; }
.step.active { color: var(--fg); border-bottom-color: var(--accent); }
/* 前置未满足用 --fg-dis，与「就绪未做」的 --fg-2 明确区分 */
.step.blocked { color: var(--fg-dis); }
/* 序号 14px，比 13px 的标签略大：设计稿里它既是编号也是状态指示，
   压到与正文同级会读不出来 */
.step .num { font-size: 14px; line-height: 1; color: var(--fg-3); }
.step .num.dis { color: var(--fg-dis); }
.step.active .txt { font-weight: 500; }
.gate { margin: 0 0 0 auto; }

/* flex 列而非 height:100%：后者在带 padding 的滚动容器里会溢出 padding 的高度，
   表现为内容卡片底边被切掉一截 */
.body { flex: 1; min-height: 0; overflow-y: auto; padding: 22px 24px 28px;
        display: flex; flex-direction: column; }

.status {
  height: var(--statusbar); flex: none;
  display: flex; align-items: center; gap: 10px;
  padding: 0 24px; border-top: 1px solid var(--line); background: var(--surface);
  font-size: 13px;
}
.status .state { color: var(--fg-2); }
.err-text { color: var(--err); margin-left: 8px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

.plan { margin: 12px 0 0; padding-left: 20px; }
.plan li { margin: 6px 0; display: flex; align-items: center; gap: 10px; font-size: 13px; }
.warn-line { margin: 16px 0 0; line-height: 1.7; }
.err-line { margin: 8px 0 0; line-height: 1.7; color: var(--warn); }
</style>
