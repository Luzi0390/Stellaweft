<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { Bookmark, MessageSquare, Search, SlidersHorizontal, Star, Network, X } from '@lucide/vue'
import {
  names,
  spaces,
  states,
  types,
  tx,
  t,
  people,
  query,
  scope,
  viewName,
  page,
  space,
  book,
  stars,
  toggleStar,
  visible,
  active,
  go,
} from './state'
import type { Study } from './data'

const field = ref<HTMLInputElement>()
const advanced = ref(false)
const kind = ref('')
const status = ref('')
const topic = ref('')
const author = ref(-1)
const important = ref(false)
const history = ref(false)
const replies = ref(true)
const from = ref('')
const to = ref('')
function clear() {
  query.value = kind.value = status.value = topic.value = from.value = to.value = ''
  author.value = -1
  important.value = history.value = false
  replies.value = true
}
function init() {
  clear()
  advanced.value = false
  if (page.value === 'search') nextTick(() => field.value?.focus())
  else scope.value = page.value === 'space' ? space.value : -1
}
onMounted(init)
watch(scope, () => (topic.value = ''))
const source = computed(() => {
  const list = visible.value.filter((s) => (scope.value === -1 ? s.space !== 0 : s.space === scope.value))
  if (page.value === 'recent' || page.value === 'saved') {
    const order = page.value === 'recent' ? book.value.recent : stars.value
    return list.filter((s) => order.includes(s.id)).sort((a, b) => order.indexOf(a.id) - order.indexOf(b.id))
  }
  if (page.value === 'important') return list.filter((s) => s.important)
  if (page.value === 'questions') return list.filter((s) => s.kind === 'question' && !s.resolved)
  return list
})
const topics = computed(() => new Map(source.value.map((s) => [s.topic[0], tx(s.topic)])))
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
function matches(s: Study) {
  if (!term.value) return []
  return [s.title, s.summary, s.body, ...(replies.value ? s.replies.map((r) => r.text) : [])].flatMap(
    (pair, i) => {
      const parts = excerpt(tx(pair))
      return parts ? [{ parts, reply: Math.max(0, i - 2) }] : []
    }
  )
}
const results = computed(() =>
  source.value
    .filter(
      (s) =>
        (history.value || active(s) || ['recent', 'saved'].includes(page.value)) &&
        (!topic.value || s.topic[0] === topic.value) &&
        (!kind.value || s.kind === kind.value) &&
        (!status.value || s.status === status.value) &&
        (author.value < 0 || s.author === author.value) &&
        (!important.value || s.important) &&
        (!from.value || s.date >= from.value) &&
        (!to.value || s.date.slice(0, 10) <= to.value)
    )
    .map((s) => ({ s, hits: matches(s) }))
    .filter(({ s, hits }) => !term.value || 'r' + s.id === term.value || hits.length)
)
const scoped = computed(() => page.value !== 'space')
</script>
<template>
  <div class="wrap library">
    <div class="between">
      <h1>
        {{ viewName }} <small>{{ results.length }}</small>
      </h1>
      <button class="bordered" v-if="scope >= 0" @click="go('graph/' + scope)">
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
      <select v-if="scoped" v-model="scope" :aria-label="t('搜索范围', 'Scope')">
        <option :value="-1">{{ t('全部共享空间', 'All shared spaces') }}</option>
        <option v-for="id in spaces" :value="id" :key="id">{{ tx(names[id]) }}</option>
      </select>
      <button class="bordered" @click="advanced = !advanced">
        <SlidersHorizontal />{{ t('筛选', 'Filters') }}
      </button>
    </div>
    <div v-if="advanced" class="filters card">
      <select v-model="kind" aria-label="Type">
        <option value="">{{ t('全部类型', 'All types') }}</option>
        <option v-for="(k, id) in types" :value="id" :key="id">{{ tx(k) }}</option>
      </select>
      <select v-model="author" aria-label="Author">
        <option :value="-1">{{ t('全部作者', 'All authors') }}</option>
        <option v-for="(person, id) in people" :key="id" :value="id">{{ tx(person) }}</option>
      </select>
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
      <label v-if="!['recent', 'saved'].includes(page)"
        ><input v-model="history" type="checkbox" />{{
          t('含已废弃、已反驳', 'Include obsolete and refuted')
        }}</label
      >
      <button class="link" @click="clear"><X />{{ t('重置', 'Reset') }}</button>
    </div>
    <div class="topics">
      <button :class="{ on: !topic }" @click="topic = ''">{{ t('全部主题', 'All topics') }}</button
      ><button v-for="[id, name] of topics" :key="id" :class="{ on: topic === id }" @click="topic = id">
        {{ name }}
      </button>
    </div>
    <div class="card">
      <div v-if="!results.length" class="empty">
        {{ t('暂无符合条件的研究', 'No matching research') }}<br /><button class="link" @click="clear">
          {{ t('清除筛选', 'Clear filters') }}
        </button>
      </div>
      <section v-for="{ s, hits } in results" :key="s.id">
        <div class="between">
          <small class="row"
            ><i class="dot" :class="'s' + s.space"></i>{{ tx(names[s.space]) }} · R{{ s.id }} ·
            {{ tx(types[s.kind]) }}<Star v-if="s.important"
          /></small>
          <button
            class="icon"
            :class="{ chosen: stars.includes(s.id) }"
            @click="toggleStar(s.id)"
            aria-label="Save"
          >
            <Bookmark />
          </button>
        </div>
        <button class="title" @click="go('read/' + s.id)">{{ tx(s.title) }}</button>
        <p v-if="!hits.length">{{ tx(s.summary) }}</p>
        <button
          class="hit"
          v-for="(hit, i) in hits.filter((h, j) => h.reply || !j)"
          :key="i"
          @click="go('read/' + s.id + (hit.reply ? '/' + hit.reply : ''))"
        >
          <span v-if="hit.reply">{{ t('回复', 'Reply') }} #{{ hit.reply }} · </span>{{ hit.parts[0]
          }}<mark>{{ hit.parts[1] }}</mark
          >{{ hit.parts[2] }}
        </button>
        <small class="row details"
          ><span :class="{ warn: !active(s) }">{{ tx(states[s.status]) }}</span
          >{{ tx(people[s.author]) }} · {{ s.date.slice(0, 10) }} <MessageSquare />{{
            s.replies.length
          }}</small
        >
      </section>
    </div>
  </div>
</template>

<style scoped>
.library {
  max-width: 1140px;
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
input[type='date'] {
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
