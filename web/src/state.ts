import { computed, ref, watch } from 'vue'
import { api, type Study, type Workspace, type Session } from './api'

export function saved<T>(name: string, fallback: T) {
  const key = 'stellaweft.ui.' + name
  let initial = fallback
  try {
    initial = JSON.parse(localStorage.getItem(key) ?? 'null') ?? fallback
  } catch {}
  const value = ref<T>(initial)
  watch(
    value,
    (next) => {
      try {
        localStorage.setItem(key, JSON.stringify(next))
      } catch {}
    },
    { deep: true, flush: 'sync' }
  )
  return value
}

export const en = saved('en', false)
export const dark = saved('dark', false)
export const t = (zh: string, english: string) => (en.value ? english : zh)
type Pair = [string, string]
export const tx = (v: Pair) => t(...v)
export const types: Record<Study['kind'], Pair> = {
  finding: ['研究发现', 'Finding'],
  design: ['设计方案', 'Design'],
  decision: ['决策', 'Decision'],
  note: ['研究笔记', 'Note'],
  progress: ['研究进度', 'Progress'],
  question: ['问题', 'Question'],
}
export const states: Record<Study['status'], Pair> = {
  verified: ['已验证', 'Verified'],
  hypothesis: ['待验证', 'Hypothesis'],
  disputed: ['有争议', 'Disputed'],
  refuted: ['已反驳', 'Refuted'],
  obsolete: ['已废弃', 'Obsolete'],
}
export const active = (s: Study) => s.status !== 'obsolete' && s.status !== 'refuted'
export const session = ref<Session>()
export const workspace = ref<Workspace>()
export const spaces = computed(() => workspace.value?.spaces ?? [])
export const shared = computed(() => spaces.value.filter((s) => !s.private))
export const personal = computed(() => spaces.value.find((s) => s.private))
export const names = computed(() => Object.fromEntries(spaces.value.map((s) => [s.id, s.name])))
export const dateText = (date: string) =>
  new Date(date).toLocaleString(en.value ? 'en' : 'zh-CN', {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
export const route = ref('')
export const page = computed(() => {
  const [p, , section] = route.value.split('/')
  if (p === 'space' && section === 'record') return 'read'
  if (p === 'space' && section === 'graph') return 'graph'
  return p || 'home'
})
export const space = computed(() =>
  route.value.startsWith('space/') ? Number(route.value.split('/')[1]) : 0
)
export const current = computed(() => spaces.value.find((s) => s.id === space.value))
export const record = computed(() => Number(route.value.split('/')[3]))
export const overlay = ref('')
export const drawer = ref(false)
export const notice = ref('')
let timeout: number
export function toast(text: string) {
  notice.value = text
  clearTimeout(timeout)
  timeout = window.setTimeout(() => (notice.value = ''), 3000)
}
export function requestError(error: unknown, fallback: string) {
  if (error instanceof Error && error.name === 'TimeoutError')
    return t('请求超过 15 秒，请重试。', 'Request timed out after 15 seconds. Please retry.')
  if (error instanceof TypeError)
    return t('网络连接中断，请检查网络后重试。', 'Connection failed. Check your network and retry.')
  const id = (error as { requestId?: string })?.requestId
  return id ? fallback + t(' 请求编号 ', ' Request ID ') + id : fallback
}
export function failure(error: unknown) {
  if (error instanceof Error && error.name === 'AbortError') return
  toast(requestError(error, t('操作失败，请检查连接或访问权限。', 'Request failed. Check your connection or access.')))
}
export async function toggleStar(study: Study) {
  const next = !study.favorite
  try {
    await api('favorites/' + study.id + '?space=' + study.space, next ? 'PUT' : 'DELETE')
    study.favorite = next
  } catch (error) {
    failure(error)
  }
}

export function studyPath(s: Pick<Study, 'space' | 'id'>, reply?: number) {
  return 'space/' + s.space + '/record/' + s.id + (reply ? '/reply/' + reply : '')
}
export function graphPath(id: number, focus?: number) {
  return 'space/' + id + '/graph' + (focus ? '/' + focus : '')
}

export function sync() {
  const next = location.hash.slice(1).replace(/^\//, '')
  const valid =
    /^(home|library|saved|recent|search|important|questions|resolved|space\/[1-9]\d*(?:\/graph(?:\/\d+)?|\/record\/\d+(?:\/reply\/\d+)?)?)$/.test(
      next
    )
  route.value = valid ? next : 'home'
  drawer.value = false
  overlay.value = ''
}
export function go(next: string) {
  if (!location.hash) history.replaceState(null, '', '#/' + route.value)
  if (location.hash !== '#/' + next) history.pushState({ from: route.value }, '', '#/' + next)
  sync()
}
window.addEventListener('hashchange', sync)
export const searchSpace = ref(0)
export function searchHere() {
  if (page.value === 'search') {
    document.querySelector<HTMLInputElement>('.tools input[type=search]')?.focus()
    return
  }
  searchSpace.value = current.value?.id ?? shared.value[0]?.id ?? 0
  go('search')
}
export const viewName = computed(
  () =>
    ({
      home: t('研究概览', 'Overview'),
      library: t('全部研究', 'All research'),
      saved: t('我的收藏', 'Saved'),
      recent: t('阅读历史', 'History'),
      search: t('搜索研究', 'Search'),
      important: t('重要研究', 'Important'),
      questions: t('待解决问题', 'Open questions'),
      resolved: t('已解决问题', 'Resolved questions'),
      graph: t('关系图谱', 'Graph'),
      space: current.value?.name,
      read: current.value?.name,
    })[page.value] || 'Stellaweft'
)

export async function copyText(text: string) {
  let copied = false
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
      copied = true
    }
  } catch {
    // Permission may be denied even on a secure origin.
  }
  if (!copied) {
    const previous = document.activeElement
    const field = document.createElement('textarea')
    field.value = text
    field.readOnly = true
    field.style.cssText = 'position:fixed;left:0;top:0;opacity:0;pointer-events:none'
    // Content outside a modal dialog is inert, including temporary text fields.
    const parent = document.querySelector('dialog[open]') ?? document.body
    try {
      parent.appendChild(field)
      field.focus({ preventScroll: true })
      field.select()
      if (document.activeElement === field) copied = document.execCommand('copy')
    } catch {
      // The caller will show the selected text for manual copying.
    } finally {
      field.remove()
      if (previous instanceof HTMLElement) previous.focus({ preventScroll: true })
    }
  }
  if (copied) toast(t('已复制', 'Copied'))
  return copied
}
