<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import {
  Activity,
  LoaderCircle,
  ArrowRight,
  BookOpen,
  Bookmark,
  CalendarDays,
  ChevronRight,
  CircleHelp,
  Files,
  Layers,
  MessageSquare,
  Star,
} from '@lucide/vue'
import { api, type Activity as EventItem, type Overview, type Page } from './api'
import {
  shared,
  types,
  tx,
  t,
  en,
  go,
  toggleStar,
  names,
  dateText,
  overlay,
  studyPath,
  requestError,
  failure,
  workspace,
} from './state'

const props = defineProps<{ revision: number }>()
const stream = ref<HTMLElement>()
let loading = false
let pending = false
const dashboard = ref<Overview>()
const feed = ref(0)
const events = ref<EventItem[]>([])
const offset = ref<number>()
const busy = ref(false)
const failed = ref('')
const retry = ref<{ index: number; start: number; message: string }>()
const resume = computed(
  () => dashboard.value?.resume ?? dashboard.value?.important[0] ?? dashboard.value?.activity[0]?.study
)
async function load() {
  if (loading || busy.value) {
    pending = true
    return
  }
  loading = true
  pending = false
  failed.value = ''
  try {
    const next = await api<Overview>('overview')
    // Keep the current row in view when new entries are inserted above it.
    const main = stream.value?.closest('main')
    const top = main?.getBoundingClientRect().top ?? 0
    const anchor = main?.scrollTop && stream.value
      ? Array.from(stream.value.querySelectorAll('.event')).find(el => el.getBoundingClientRect().bottom > top)
      : undefined
    const before = anchor?.getBoundingClientRect().top
    if (!dashboard.value) {
      events.value = next.activity
      offset.value = next.activity_next_offset
    } else if (!feed.value && !retry.value) {
      events.value = latest(next.activity.concat(events.value))
      offset.value = events.value.length < next.count ? events.value.length : undefined
    }
    dashboard.value = next
    await nextTick()
    if (main && anchor?.isConnected && before !== undefined)
      main.scrollTop += anchor.getBoundingClientRect().top - before
  } catch (error) {
    if (dashboard.value) failure(error)
    else failed.value = requestError(error, t('概览加载失败。', 'Overview unavailable.'))
  } finally {
    loading = false
    if (pending) load()
  }
}
watch(() => props.revision, load, { immediate: true })
const stats = computed(
  () =>
    [
      [Files, t('共享研究', 'Shared research'), dashboard.value?.count ?? 0, 'library'],
      [Layers, t('共享空间', 'Shared spaces'), shared.value.length, 'spaces'],
      [CircleHelp, t('待解决问题', 'Open questions'), dashboard.value?.questions ?? 0, 'questions'],
      [MessageSquare, t('未读动态', 'Unread updates'), workspace.value?.unread ?? 0, 'updates'],
    ] as const
)
function latest(all: EventItem[]) {
  const keys = new Set<string>()
  return all.filter((a) => {
    const key = studyPath(a.study)
    if (keys.has(key)) return false
    keys.add(key)
    return true
  })
}
async function selectFeed(index: number, start = 0) {
  if (busy.value) return
  busy.value = true
  retry.value = undefined
  try {
    const filter = ['', 'records', 'replies'][index]
    const result = await api<Page<EventItem>>(
      'activity?offset=' + start + (filter ? '&filter=' + filter : '')
    )
    // New activity can move a study across the page boundary between requests.
    const all = start ? events.value.concat(result.items) : result.items
    events.value = index ? all : latest(all)
    offset.value = result.next_offset
    feed.value = index
  } catch (error) {
    retry.value = { index, start, message: requestError(error, t('动态加载失败。', 'Activity unavailable.')) }
  } finally {
    busy.value = false
    if (pending) load()
  }
}
</script>

<template>
  <div class="empty" v-if="failed" role="alert">
    {{ failed }}
    <button class="link" @click="load">{{ t('重试', 'Try again') }}</button>
  </div>
  <div class="wrap" v-if="dashboard">
    <div class="between heading">
      <h1>{{ t('研究概览', 'Research overview') }}</h1>
      <span class="row"
        ><CalendarDays />{{ new Date().toLocaleDateString(en ? 'en' : 'zh-CN', { dateStyle: 'full' }) }}</span
      >
    </div>
    <section v-if="resume" class="hero">
      <div class="row">
        <BookOpen />{{
          dashboard.resume ? t('继续阅读', 'Continue reading') : t('精选研究', 'Featured research')
        }}<em />{{ names[resume.space] }} · R{{ resume.id }}
      </div>
      <h2 class="clamp">{{ resume.title }}</h2>
      <div class="row action">
        <button @click="go(studyPath(resume))">
          {{ dashboard.resume ? t('继续阅读', 'Resume') : t('开始阅读', 'Read study') }}<ArrowRight />
        </button>
        <template v-if="resume.position"
          ><span class="track"><i :style="{ width: resume.position + '%' }"></i></span
          >{{ resume.position }}%</template
        >
        <template v-else>{{ resume.author }} · {{ resume.topic }}</template>
      </div>
    </section>
    <section class="hero" v-else>
      <div class="row"><BookOpen /> Stellaweft</div>
      <h2>{{ t('欢迎来到研究阅览室', 'Welcome to the reading room') }}</h2>
      <div class="row action">
        {{
          t(
            '共享研究将在这里显示。你可以通过 Agent 发布研究。',
            'Shared research will appear here. Publish through your Agent.'
          )
        }}
      </div>
    </section>
    <div class="card stats">
      <button
        v-for="[icon, label, n, key] in stats"
        :key="key"
        @click="key === 'updates' || key === 'spaces' ? (overlay = key) : go(key)"
      >
        <span class="metric"><component :is="icon" /></span>
        <span
          ><small>{{ label }}</small
          ><strong>{{ n }}</strong></span
        >
      </button>
    </div>
    <div class="dashboard">
      <section class="card stream" ref="stream">
        <div class="sectiontitle">
          <h2 class="row"><Activity />{{ t('最近动态', 'Activity') }}</h2>
          <div class="tabs">
            <button
              v-for="(label, i) in [t('最新', 'Latest'), t('研究', 'Studies'), t('回复', 'Replies')]"
              :key="i"
              :class="{ active: feed === i }"
              :disabled="busy"
              @click="selectFeed(i)"
            >
              {{ label }}
            </button>
          </div>
        </div>
        <button
          v-for="a in events"
          :key="studyPath(a.study, feed ? a.reply?.id : undefined)"
          class="event"
          @click="go(studyPath(a.study, a.reply?.id))"
        >
          <span class="avatar" :class="'a' + ((a.reply || a.study).author.charCodeAt(0) % 5)">{{
            (a.reply || a.study).author[0]
          }}</span>
          <span class="event-info">
            <span class="row who"
              ><b>{{ (a.reply || a.study).author }}</b
              >{{
                a.reply ? t('回复了研究', 'replied') : t('发布了', 'shared') + ' ' + tx(types[a.study.kind])
              }}<time>{{ dateText((a.reply || a.study).date) }}</time></span
            >
            <strong class="cut">{{ a.study.title }}</strong>
            <span v-if="a.reply" class="cut excerpt">{{ a.reply.text }}</span>
            <small class="row"
              ><i class="dot" :class="'s' + (((a.study.space - 1) % 3) + 1)"></i>{{ names[a.study.space]
              }}<span>·</span> R{{ a.study.id }}</small
            >
          </span>
        </button>
        <div v-if="!events.length" class="empty">{{ t('暂无动态', 'No activity yet') }}</div>
        <div v-if="retry" class="more" role="alert">
          {{ retry.message }}
          <button class="link" @click="selectFeed(retry.index, retry.start)">{{ t('重试', 'Retry') }}</button>
        </div>
        <button v-else-if="busy || offset" class="more link" @click="selectFeed(feed, offset)" :disabled="busy" :aria-busy="busy">
          <template v-if="busy"><LoaderCircle class="spin" />{{ t('加载中…', 'Loading…') }}</template>
          <template v-else>{{ t('加载更多动态', 'More activity') }}<ChevronRight /></template>
        </button>
      </section>
      <div class="stack">
        <section v-for="(list, i) in [dashboard.important, dashboard.open]" :key="i" class="card picks">
          <div class="sectiontitle">
            <h2 class="row">
              <CircleHelp v-if="i" /><Star v-else class="gold" />{{
                i ? t('待解决问题', 'Open questions') : t('重要研究', 'Important research')
              }}
            </h2>
            <button class="link" @click="go(i ? 'questions' : 'important')">
              {{ t('全部', 'All') }}<ChevronRight />
            </button>
          </div>
          <p v-if="!list.length" class="empty">{{ t('暂无记录', 'No records yet') }}</p>
          <div v-for="s in list.slice(0, 3)" :key="studyPath(s)" class="pick">
            <button @click="go(studyPath(s))">
              <strong class="clamp">{{ s.title }}</strong>
              <small class="row"
                ><i class="dot" :class="'s' + (((s.space - 1) % 3) + 1)"></i>{{ names[s.space] }} · R{{
                  s.id
                }}</small
              >
            </button>
            <button
              class="icon"
              :class="{ chosen: s.favorite }"
              :aria-label="t('切换收藏', 'Toggle saved')"
              @click="toggleStar(s)"
            >
              <Bookmark />
            </button>
          </div>
        </section>
      </div>
    </div>
  </div>
</template>

<style scoped>
.heading {
  margin-bottom: 20px;
}
.heading span {
  font-size: 13px;
  color: var(--sub);
}
.hero {
  background: #322f78 url('./night.webp') center 45% / cover;
  color: white;
  padding: 30px 36px;
  min-height: clamp(200px, 16vw, 252px);
  border-radius: 16px;
  display: flex;
  flex-direction: column;
  justify-content: center;
}
.hero .row {
  font-size: 13px;
  color: #eeebff;
  gap: 10px;
}
.hero em {
  height: 12px;
  width: 1px;
  background: #ffffff66;
  margin: 0 3px;
}
.hero h2 {
  font-size: clamp(22px, 2.1vw, 34px);
  margin: 12px 0 22px;
  line-height: 1.4;
  max-width: 62%;
  letter-spacing: 0.01em;
  text-shadow: 0 1px 12px #15134624;
}
.hero button {
  background: white;
  color: #443696;
  border-radius: 9px;
  padding: 10px 18px;
  font-weight: 600;
  gap: 14px;
  margin-right: 8px;
}
.hero button:hover {
  background: #eae8fe;
}
.track {
  display: block;
  width: 100px;
  height: 4px;
  background: #ffffff40;
  border-radius: 3px;
}
.track i {
  display: block;
  height: 100%;
  background: #fff;
  border-radius: 3px;
}
.stats {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  padding: 21px 0;
  margin: 20px 0;
}
.stats button {
  justify-content: start;
  gap: 15px;
  text-align: left;
  padding: 0 clamp(14px, 2.5vw, 46px);
  border-left: 1px solid var(--border);
}
.stats button:first-child {
  border: none;
}
.metric {
  width: 44px;
  height: 44px;
  border-radius: 13px;
  display: grid;
  place-items: center;
  color: #7060de;
  background: #efecff;
}
.metric svg {
  width: 22px;
  height: 22px;
}
.stats button:nth-child(2) .metric {
  color: #437acf;
  background: #e7f1ff;
}
.stats button:nth-child(3) .metric {
  color: #cd7f1e;
  background: #fff1dc;
}
.stats button:last-child .metric {
  color: #228e80;
  background: #ddf6f0;
}
.stats small,
.stats strong {
  display: block;
}
.stats strong {
  font-size: 25px;
  font-weight: 600;
  line-height: 1.2;
  font-variant-numeric: tabular-nums;
}
.dashboard {
  display: grid;
  grid-template-columns: 1.53fr 1fr;
  gap: 20px;
  align-items: start;
}
.stack {
  display: grid;
  gap: 20px;
  min-width: 0;
}
.sectiontitle svg {
  color: var(--accent);
  width: 19px;
  height: 19px;
}
.sectiontitle .gold {
  color: #e5a336;
  fill: #ffdf8050;
}
.sectiontitle .link svg {
  color: inherit;
  width: 14px;
}
.event,
.pick {
  display: flex;
  align-items: start;
  gap: 12px;
  text-align: left;
  border-bottom: 1px solid var(--border);
  padding: 16px 0;
  margin: 0 22px;
  width: calc(100% - 44px);
}
.event:last-child,
.pick:last-child {
  border: none;
}
.event-info {
  flex: 1;
  min-width: 0;
}
.who {
  font-size: 13px;
  color: var(--sub);
}
.who b {
  font-size: 14px;
  color: var(--ink);
}
time {
  margin-left: auto;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
.event strong {
  display: block;
  margin-top: 4px;
  font-size: 15px;
}
.excerpt {
  display: block;
  color: var(--sub);
  font-size: 13px;
  margin: 4px 0;
}
small.row {
  margin-top: 7px;
  gap: 7px;
}
.dot {
  width: 7px;
  height: 7px;
  margin: 0;
  border-radius: 50%;
}
.pick {
  align-items: center;
  justify-content: space-between;
}
.pick button:first-child {
  text-align: left;
  flex-direction: column;
  align-items: start;
  gap: 0;
}
.pick .icon {
  margin-right: -6px;
}
.picks {
  padding-bottom: 6px;
}
.spin {
  animation: spin 1s linear infinite;
}
@keyframes spin {
  to { transform: rotate(360deg); }
}
@media (prefers-reduced-motion: reduce) {
  .spin { animation: none; }
}
.more {
  text-align: center;
  overflow-wrap: anywhere;
  padding: 17px;
  width: 100%;
}
@media (max-width: 1120px) {
  .stats button {
    gap: 9px;
    padding: 0 16px;
  }
  .dashboard {
    grid-template-columns: 1.34fr 1fr;
    gap: 15px;
  }
}
@media (max-width: 800px) {
  .dashboard {
    grid-template-columns: 1fr;
  }
  .stats {
    grid-template-columns: repeat(2, 1fr);
    gap: 18px 0;
  }
  .stats button:nth-child(3) {
    border: none;
  }
  .hero {
    padding: 24px;
  }
  .heading span {
    font-size: 11px;
  }
}
@media (max-width: 570px) {
  .hero {
    padding: 18px;
    min-height: 193px;
    background-position: 74% 50%;
    background-image: linear-gradient(90deg, #212055cc, transparent), url('./night.webp');
  }
  .hero h2 {
    max-width: 85%;
    font-size: 21px;
    -webkit-line-clamp: 3;
  }
  .hero .row {
    font-size: 12px;
    gap: 6px;
  }
  .hero button {
    padding: 8px 11px;
  }
  .stats {
    margin: 14px 0;
    padding: 14px 0;
  }
  .stats button {
    padding: 0 12px;
  }
  .metric {
    width: 35px;
    height: 35px;
    border-radius: 10px;
  }
  .stats strong {
    font-size: 21px;
  }
  .event,
  .pick {
    margin: 0 15px;
    width: calc(100% - 30px);
    gap: 9px;
  }
  .heading span {
    display: none;
  }
}
</style>
