<script setup lang="ts">
import { onMounted, ref } from 'vue'
import Modal from '../Modal.vue'
import { ProjectService, SystemService } from '../../../bindings/huaben-factory/internal/services'
import { attempt, refreshProjects, goStories } from '../../lib/store'
import { dialog, closeDialog } from '../../lib/dialogs'

// 新建与编辑共用一份表单：字段相同，差别只在工作目录是否可改。
const props = defineProps<{ mode: 'create' | 'edit' }>()

const form = ref({ name: '', description: '', workDir: '' })
const defaultDir = ref('')
const busy = ref(false)

onMounted(async () => {
  if (props.mode === 'edit' && dialog.project) {
    const p = dialog.project
    form.value = { name: p.name, description: p.description, workDir: p.workDir }
    return
  }
  // 默认目录先展示出来，用户才知道「不填」意味着放哪
  defaultDir.value = (await attempt(() => ProjectService.DefaultWorkDir())) ?? ''
})

async function pickDir() {
  const d = await attempt(() => SystemService.PickDirectory('选择项目工作目录'))
  if (d) form.value.workDir = d
}

async function submit() {
  if (!form.value.name.trim() || busy.value) return
  busy.value = true
  const name = form.value.name.trim()
  const description = form.value.description.trim()

  if (props.mode === 'edit') {
    const r = await attempt(() => ProjectService.Update(dialog.projectId, { name, description }))
    busy.value = false
    if (!r) return
    closeDialog()
    await refreshProjects()
    return
  }

  const p = await attempt(() =>
    ProjectService.Create({ name, description, workDir: form.value.workDir.trim() }),
  )
  busy.value = false
  if (!p) return
  closeDialog()
  await refreshProjects()
  goStories(p.projectId, true)
}
</script>

<template>
  <Modal :title="mode === 'edit' ? '编辑项目' : '新建项目'" @close="closeDialog">
    <label class="field">
      <span>名称</span>
      <input v-model="form.name" placeholder="如：科普系列" autofocus @keyup.enter="submit" />
    </label>
    <label class="field mt">
      <span>简介</span>
      <input v-model="form.description" placeholder="面向中学生的科学常识短片" />
    </label>

    <label class="field mt">
      <span>工作目录</span>
      <div v-if="mode === 'create'" class="row">
        <input v-model="form.workDir" :placeholder="defaultDir" />
        <button class="ghost" @click="pickDir">自定义</button>
      </div>
      <input v-else :value="form.workDir" class="mono" disabled />
    </label>
    <p class="note mt-s">
      {{ mode === 'create'
        ? '留空即使用上方默认目录。目录一经绑定不可更改。'
        : '工作目录一经绑定即锁定，避免既有产物与新路径失联。' }}
    </p>

    <template #actions>
      <button class="ghost" @click="closeDialog">取消</button>
      <button class="primary" :disabled="!form.name.trim() || busy" @click="submit">
        {{ mode === 'edit' ? '保存' : '创建' }}
      </button>
    </template>
  </Modal>
</template>

<style scoped>
.row { display: flex; gap: 8px; }
.row button { flex: none; }
.mt { margin-top: 16px; }
.mt-s { margin-top: 8px; }
</style>
