<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { Bookmark, MessageSquare, Search, SlidersHorizontal, Star, Network, X } from '@lucide/vue'
import {
  names,
  spaces,
  states,
  types,
  tx,
  t,
  viewName,
  page,
  space,
  searchSpace,
  toggleStar,
  active,
  go,
  studyPath,
  graphPath,
  failure,
} from './state'
import { api, params, type Page, type Study, type Topic } from './api'

const mode = page.value
const heading = computed(() => (page.value === mode ? viewName.value : ''))
const scope = ref(mode === 'space' ? space.value : mode === 'search' ? searchSpace.value : 0)
const query = ref('')
const results = ref<Study[]>([])
const topics = ref<Topic[]>([])
const next = ref<number>()
const busy = ref(false)
const failed = ref(false)
const filters: Record<string, string> = {
  saved: 'favorites',
  recent: 'recent',
  questions: 'questions',
  resolved: 'resolved',
  important: 'important',
}
const field = ref<HTMLInputElement>()
const advanced = ref(false)
const kind = ref('')
const status = ref('')
const topic = ref('')
const author = ref('')
const important = ref(false)
const history = ref(false)
const replies = ref(true)
const from = ref('')
const to = ref('')
function clear() {
  query.value = kind.value = status.value = topic.value = from.value = to.value = ''
  author.value = ''
  important.value = history.value = false
  replies.value = true
}
onMounted(() => {
  if (mode === 'search') field.value?.focus()
})
watch(scope, () => (topic.value = ''))
const options = computed(() =>
  params({
    space: scope.value || undefined,
    filter: filters[mode],
    q: query.value.trim(),
    history: history.value,
    kind: kind.value,
    status: status.value,
    author: author.value.trim(),
    important: important.value,
    topic: topic.value,
    replies: replies.value ? undefined : 0,
    from: from.value,
    to: to.value,
  })
)
let controller: AbortController | undefined
let debounce = 0
watch(
  options,
  (_, previous) => {
    controller?.abort()
    clearTimeout(debounce)
    busy.value = true
    failed.value = false
    results.value = []
    next.value = undefined
    debounce = window.setTimeout(() => load(), previous === undefined ? 0 : 230)
  },
  { immediate: true }
)
onUnmounted(() => {
  clearTimeout(debounce)
  controller?.abort()
})
async function load(offset = 0) {
  controller?.abort()
  const current = (controller = new AbortController())
  busy.value = true
  failed.value = false
  try {
    const path = (query.value.trim() ? 'search' : 'records') + '?offset=' + offset + '&' + options.value
    const result = await api<Page<Study> & { topics: Topic[] }>(path, 'GET', undefined, current.signal)
    if (current.signal.aborted) return
    results.value = offset ? results.value.concat(result.items) : result.items
    topics.value = result.topics
    next.value = result.next_offset
  } catch (error) {
    if (!current.signal.aborted) {
      failed.value = true
      failure(error)
    }
  } finally {
    if (!current.signal.aborted) busy.value = false
  }
}
const term = computed(() => query.value.trim().toLocaleLowerCase())
function excerpt(text: string) {
  const at = text.toLowerCase().indexOf(term.value)
  if (at < 0) return
  const start = Math.max(0, at - 30)
  return [
    (start ? '…' : '') + text.slice(start, at),
    text.slice(at, at + term.value.length),
    text.slice(at + term.value.length, at + term.value.length + 86),
  ]
}
const rows = computed(() =>
  results.value.map((s) => ({
    s,
    hit: term.value && (excerpt(s.hit?.text || '') || excerpt(s.summary) || excerpt(s.title)),
  }))
)
</script>
<template>
  <div class="wrap library">
    <div class="between">
      <h1>
        {{ heading }} <small>{{ results.length }}{{ next ? '+' : '' }}</small>
      </h1>
      <button class="bordered" v-if="scope" @click="go(graphPath(scope))">
        <Network />{{ t('空间图谱', 'Space graph') }}
      </button>
    </div>
    <div class="tools">
      <label class="row"
        ><Search /><input
          type="search"
          ref="field"
          v-model="query"
          :placeholder="t('搜索标题、正文、回复或 R 编号', 'Search title, text, replies or R number')"
      /></label>
      <select v-if="mode !== 'space'" v-model="scope" :aria-label="t('搜索范围', 'Scope')">
        <option :value="0">{{ t('全部共享空间', 'All shared spaces') }}</option>
        <option v-for="s in spaces" :value="s.id" :key="s.id">{{ s.name }}</option>
      </select>
      <button class="bordered" @click="advanced = !advanced">
        <SlidersHorizontal />{{ t('筛选', 'Filters') }}
      </button>
    </div>
    <div v-if="advanced" class="filters card">
      <select v-if="mode !== 'questions' && mode !== 'resolved'" v-model="kind" aria-label="Type">
        <option value="">{{ t('全部类型', 'All types') }}</option>
        <option v-for="(k, id) in types" :value="id" :key="id">{{ tx(k) }}</option>
      </select>
      <input v-model="author" class="author" :placeholder="t('作者昵称', 'Author nickname')" />
      <select
        v-model="status"
        aria-label="Status"
        @change="['refuted', 'obsolete'].includes(status) && (history = true)"
      >
        <option value="">{{ t('全部状态', 'All statuses') }}</option>
        <option v-for="(k, id) in states" :value="id" :key="id">{{ tx(k) }}</option>
      </select>
      <label>{{ t('从', 'From') }} <input v-model="from" type="date" /></label
      ><label>{{ t('至', 'To') }} <input v-model="to" type="date" /></label>
      <label><input v-model="important" type="checkbox" />{{ t('仅重要', 'Important only') }}</label>
      <label><input v-model="replies" type="checkbox" />{{ t('搜索回复', 'Include replies') }}</label>
      <label v-if="!['recent', 'saved'].includes(mode)"
        ><input v-model="history" type="checkbox" />{{
          t('含已废弃、已反驳', 'Include obsolete and refuted')
        }}</label
      >
      <button class="link" @click="clear"><X />{{ t('重置', 'Reset') }}</button>
    </div>
    <div class="topics">
      <button :class="{ on: !topic }" @click="topic = ''">{{ t('全部主题', 'All topics') }}</button
      ><button
        v-for="{ id, name } of topics"
        :key="id"
        :class="{ on: topic === String(id) }"
        @click="topic = String(id)"
      >
        {{ name }}
      </button>
    </div>
    <div class="card">
      <div v-if="!busy && !failed && !results.length" class="empty">
        {{ t('暂无符合条件的研究', 'No matching research') }}<br /><button class="link" @click="clear">
          {{ t('清除筛选', 'Clear filters') }}
        </button>
      </div>
      <section v-for="{ s, hit } in rows" :key="studyPath(s)">
        <div class="between">
          <small class="row"
            ><i class="dot" :class="'s' + (((s.space - 1) % 3) + 1)"></i>{{ names[s.space] }} · R{{ s.id }} ·
            {{ tx(types[s.kind]) }}<Star v-if="s.important"
          /></small>
          <button class="icon" :class="{ chosen: s.favorite }" @click="toggleStar(s)" aria-label="Save">
            <Bookmark />
          </button>
        </div>
        <button class="title" @click="go(studyPath(s))">{{ s.title }}</button>
        <p>{{ s.summary }}</p>
        <button class="hit" v-if="hit" @click="go(studyPath(s, s.hit?.id))">
          <span v-if="s.hit">{{ t('回复', 'Reply') }} #{{ s.hit.id }} · </span>
          {{ hit[0] }}<mark>{{ hit[1] }}</mark
          >{{ hit[2] }}
        </button>
        <small class="row details"
          ><span :class="{ warn: !active(s) }">{{ tx(states[s.status]) }}</span
          >{{ s.author }} · {{ s.date.slice(0, 10) }} <MessageSquare />{{ s.reply_count }}</small
        >
      </section>
      <div class="empty" v-if="busy">{{ t('加载中…', 'Loading…') }}</div>
      <button class="option" v-else-if="failed || next" @click="load(next)">
        {{ failed ? t('重试', 'Retry') : t('加载更多研究', 'Load more studies') }}
      </button>
    </div>
  </div>
</template>

<style scoped>
.library {
  max-width: 1140px;
  overflow-wrap: anywhere;
}
.tools,
.filters,
.topics {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
}
.tools {
  margin: 22px 0 14px;
}
.tools label,
select,
input[type='date'],
.author {
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--paper);
  padding: 8px 11px;
  font-size: 13px;
  min-height: 40px;
}
.tools label {
  flex: 1;
  min-width: 230px;
  color: var(--sub);
}
input[type='search'] {
  flex: 1;
  background: transparent;
  color: var(--ink);
  border: none;
  min-width: 0;
}
.filters {
  padding: 16px;
  color: var(--text);
  font-size: 13px;
}
.filters label {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}
input {
  accent-color: var(--accent);
}
.topics {
  margin: 14px 0 18px;
  gap: 4px;
}
.topics button {
  border-radius: 7px;
  font-size: 13px;
  padding: 6px 11px;
  color: var(--sub);
}
.topics button.on {
  color: var(--accent);
  background: var(--tint);
}
section {
  padding: 15px 22px 20px;
}
section + section {
  border-top: 1px solid var(--border);
}
section .dot {
  margin: 0;
}
section small svg {
  width: 14px;
  color: var(--gold);
  fill: #e4a64350;
}
.title {
  font-size: 17px;
  font-weight: 600;
  margin: 4px 0;
}
p,
.hit {
  font-size: 14px;
  line-height: 1.7;
  color: var(--text);
  margin-top: 5px;
}
.hit {
  display: block;
  text-align: left;
  word-break: break-word;
}
.hit span {
  color: var(--accent);
}
.details {
  margin-top: 12px;
}
.details svg {
  margin-left: auto;
  color: inherit;
  fill: none;
}
.details span {
  color: var(--accent);
  background: var(--tint);
  padding: 2px 7px;
  border-radius: 5px;
}
.details .warn {
  color: var(--gold);
  background: var(--soft);
}
@media (max-width: 650px) {
  .tools label {
    min-width: 100%;
  }
  section {
    padding: 14px;
  }
}
</style>
