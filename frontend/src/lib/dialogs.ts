// 对话框由 App 统一挂载、由 store 统一驱动。
//
// 理由：新建故事、编辑/删除项目这几件事，侧栏、项目列表、故事列表都要能发起。
// 若各自内嵌一份表单，三处会各自漂移——「新建故事」的字段改一次要同步三遍。
import { reactive } from 'vue'
import type { ProjectView } from '../../bindings/huaben-factory/internal/services/models'
import type { StorySummary } from '../../bindings/huaben-factory/internal/model/models'

export type DialogKind =
  | 'none'
  | 'project-create'
  | 'project-edit'
  | 'project-delete'
  | 'story-create'
  | 'story-rename'
  | 'story-delete'

export const dialog = reactive({
  kind: 'none' as DialogKind,
  projectId: '',
  project: null as ProjectView | null,
  story: null as StorySummary | null,
})

export function closeDialog() {
  dialog.kind = 'none'
  dialog.projectId = ''
  dialog.project = null
  dialog.story = null
}

export function openProjectCreate() {
  closeDialog()
  dialog.kind = 'project-create'
}

export function openProjectEdit(p: ProjectView) {
  closeDialog()
  dialog.kind = 'project-edit'
  dialog.projectId = p.projectId
  dialog.project = p
}

export function openProjectDelete(p: ProjectView) {
  closeDialog()
  dialog.kind = 'project-delete'
  dialog.projectId = p.projectId
  dialog.project = p
}

export function openStoryCreate(projectId: string) {
  closeDialog()
  dialog.kind = 'story-create'
  dialog.projectId = projectId
}

export function openStoryRename(projectId: string, story: StorySummary) {
  closeDialog()
  dialog.kind = 'story-rename'
  dialog.projectId = projectId
  dialog.story = story
}

export function openStoryDelete(projectId: string, story: StorySummary) {
  closeDialog()
  dialog.kind = 'story-delete'
  dialog.projectId = projectId
  dialog.story = story
}
