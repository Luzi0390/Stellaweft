import { computed, ref, watch } from 'vue'
import { studies, type Pair, type Study } from './data'

export function saved<T>(name: string, fallback: T) {
  const key = 'stellaweft.demo.' + name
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
export const tx = (v: Pair) => t(...v)
export const people: Pair[] = [
  ['张三', 'Zhang San'],
  ['李四', 'Li Si'],
  ['王五', 'Wang Wu'],
  ['赵六', 'Zhao Liu'],
  ['陈七', 'Chen Qi'],
]
export const names: Pair[] = [
  ['私有研究', 'Private research'],
  ['深空观测', 'Deep space'],
  ['智能系统', 'AI systems'],
  ['材料科学', 'Materials science'],
]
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
export const dateText = (date: string) =>
  date.startsWith('2026-12-28') ? date.slice(11) : date.slice(5, 10).replace('-', '/')
export const device = saved('device', 'owner')
export const guest = computed(() => device.value === 'guest')
export const spaces = computed(() => (!device.value ? [] : guest.value ? [1, 2] : [1, 2, 3, 0]))
export const sampleReply = saved('sample-reply', false)
const newReply: Study['replies'][number] = {
  author: 2,
  date: '2026-12-28 16:00',
  text: [
    '我把缺测段前后的基线分开拟合了，七次凌日仍然可见。',
    'I fitted separate baselines on each side of the gap. All seven transits remain visible.',
  ],
}
export const visible = computed(() =>
  studies
    .filter((s) => spaces.value.includes(s.space))
    .map((s) => (sampleReply.value && s.id === 128 ? { ...s, replies: [...s.replies, newReply] } : s))
)
export const find = (id: number) => visible.value.find((s) => s.id === id)
export const favorites = saved<Record<string, number[]>>('favorites', { owner: [128, 125], guest: [] })
export const stars = computed(() => favorites.value[guest.value ? 'guest' : 'owner']!)
export function toggleStar(id: number) {
  const i = stars.value.indexOf(id)
  if (i < 0) stars.value.unshift(id)
  else stars.value.splice(i, 1)
}
interface Reading {
  last: string
  recent: number[]
  positions: Record<number, number>
  marks: Record<number, number[]>
  seen: string[]
}
const reading = saved<Record<string, Reading>>('reading', {})
export const book = computed(() => {
  const key = device.value || 'out'
  reading.value[key] ??= { last: 'home', recent: [], positions: {}, marks: {}, seen: [] }
  return reading.value[key]
})
export const route = ref('home')
export const page = computed(() => route.value.split('/')[0])
export const arg = computed(() => Number(route.value.split('/')[1]))
export const selected = computed(() => (page.value === 'read' ? find(arg.value) : undefined))
export const space = computed(
  () => selected.value?.space ?? (['space', 'graph'].includes(page.value) ? arg.value : 1)
)
export const overlay = ref('')
export const drawer = ref(false)
export const notice = ref('')
let timeout: number
export function toast(text: string) {
  notice.value = text
  clearTimeout(timeout)
  timeout = window.setTimeout(() => (notice.value = ''), 2800)
}
function sync() {
  const next = location.hash.slice(1) || book.value.last
  const [p, n] = next.split('/')
  const safe =
    ['home', 'library', 'saved', 'recent', 'search', 'important', 'questions'].includes(p) ||
    (['graph', 'space'].includes(p) && spaces.value.includes(Number(n))) ||
    (p === 'read' && find(Number(n)))
  route.value = safe ? next : 'home'
  if (device.value) book.value.last = p === 'read' && safe ? 'read/' + n : route.value
  drawer.value = false
  overlay.value = ''
}
export function go(next: string) {
  if (!location.hash) history.replaceState(null, '', '#' + route.value)
  if (location.hash !== '#' + next) history.pushState({ from: route.value }, '', '#' + next)
  sync()
}
export function login(key: string) {
  query.value = ''
  scope.value = 1
  device.value = key
  notice.value = ''
  history.replaceState(null, '', '#' + book.value.last)
  sync()
}
window.addEventListener('hashchange', sync)
sync()
export const query = ref('')
export const scope = ref(1)
const lastSpace = saved<Record<string, number>>('shared-space', {})
watch(
  space,
  (id) => {
    if (id && ['read', 'space', 'graph'].includes(page.value)) lastSpace.value[device.value] = id
  },
  { immediate: true }
)
export function searchHere() {
  if (page.value === 'search') {
    document.querySelector<HTMLInputElement>('.tools input[type=search]')?.focus()
    return
  }
  scope.value = ['space', 'graph', 'read'].includes(page.value)
    ? space.value
    : (lastSpace.value[device.value] ?? 1)
  query.value = ''
  go('search')
}
export const activity = computed(() =>
  visible.value
    .flatMap((s) => [
      { study: s, date: s.date, author: s.author, id: 'r' + s.id, reply: 0 },
      ...s.replies.map((r, i) => ({
        study: s,
        date: r.date,
        author: r.author,
        id: s.id + '-' + i,
        reply: i + 1,
      })),
    ])
    .sort((a, b) => b.date.localeCompare(a.date))
)
export const unread = computed(() => activity.value.filter((a) => !book.value.seen.includes(a.id)))
export function markSeen(key: string) {
  if (!book.value.seen.includes(key)) book.value.seen.push(key)
}
export const viewName = computed(
  () =>
    (
      ({
        home: t('研究概览', 'Overview'),
        library: t('全部研究', 'All research'),
        saved: t('我的收藏', 'Saved'),
        recent: t('阅读历史', 'Reading history'),
        search: t('搜索研究', 'Search'),
        questions: t('待解决问题', 'Open questions'),
        important: t('重要研究', 'Important'),
        graph: t('关系图谱', 'Graph'),
        space: tx(names[space.value]),
        read: tx(names[space.value]),
      }) as Record<string, string>
    )[page.value] || 'Stellaweft'
)

export async function copyText(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    toast(t('已复制', 'Copied'))
    return true
  } catch {
    toast(t('无法访问剪贴板，请手动复制', 'Clipboard unavailable. Copy manually.'))
    return false
  }
}
