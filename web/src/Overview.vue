<script setup lang="ts">
import { computed, ref } from 'vue'
import {
  Activity,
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
import {
  activity,
  unread,
  visible,
  spaces,
  types,
  people,
  tx,
  t,
  go,
  book,
  find,
  stars,
  toggleStar,
  names,
  active,
  dateText,
  overlay,
} from './state'
const feed = ref(0)
const resume = computed(() => find(book.value.recent[0]) || visible.value[0])
const important = computed(() => visible.value.filter((s) => s.space && s.important && active(s)))
const questions = computed(() =>
  visible.value.filter((s) => s.space && s.kind === 'question' && !s.resolved && active(s))
)
const stats = computed(
  () =>
    [
      [
        Files,
        t('共享研究', 'Shared research'),
        visible.value.filter((s) => s.space && active(s)).length,
        'library',
      ],
      [Layers, t('共享空间', 'Shared spaces'), spaces.value.filter(Boolean).length, 'spaces'],
      [CircleHelp, t('待解决问题', 'Open questions'), questions.value.length, 'questions'],
      [MessageSquare, t('未读动态', 'Unread updates'), unread.value.length, 'updates'],
    ] as const
)
const limit = ref(6)
function selectFeed(index: number) {
  feed.value = index
  limit.value = 6
}
const events = computed(() => {
  if (feed.value) return activity.value.filter((a) => (feed.value === 1 ? !a.reply : a.reply))
  const recent = new Set<number>()
  return activity.value.filter((a) => {
    if (recent.has(a.study.id)) return false
    recent.add(a.study.id)
    return true
  })
})
</script>

<template>
  <div class="wrap">
    <div class="between heading">
      <h1>{{ t('研究概览', 'Research overview') }}</h1>
      <span class="row"><CalendarDays />{{ t('2026 年 12 月 28 日 · 星期一', 'Monday, Dec 28, 2026') }}</span>
    </div>
    <section class="hero">
      <div class="row">
        <BookOpen />{{
          book.recent.length ? t('继续阅读', 'Continue reading') : t('精选研究', 'Featured research')
        }}<em />{{ tx(names[resume.space]) }} · R{{ resume.id }}
      </div>
      <h2 class="clamp">{{ tx(resume.title) }}</h2>
      <div class="row action">
        <button @click="go('read/' + resume.id)">
          {{ book.recent.length ? t('继续阅读', 'Resume') : t('开始阅读', 'Read study') }}<ArrowRight />
        </button>
        <template v-if="book.positions[resume.id]"
          ><span class="track"><i :style="{ width: book.positions[resume.id] + '%' }"></i></span
          >{{ book.positions[resume.id] }}%</template
        >
        <template v-else>{{ tx(people[resume.author]) }} · {{ tx(resume.topic) }}</template>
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
      <section class="card stream">
        <div class="sectiontitle">
          <h2 class="row"><Activity />{{ t('最近动态', 'Activity') }}</h2>
          <div class="tabs">
            <button
              v-for="(label, i) in [t('最新', 'Latest'), t('研究', 'Studies'), t('回复', 'Replies')]"
              :key="i"
              :class="{ active: feed === i }"
              @click="selectFeed(i)"
            >
              {{ label }}
            </button>
          </div>
        </div>
        <button
          v-for="a in events.slice(0, limit)"
          :key="a.id"
          class="event"
          @click="go('read/' + a.study.id + (a.reply ? '/' + a.reply : ''))"
        >
          <span class="avatar" :class="'a' + a.author">{{ tx(people[a.author])[0] }}</span>
          <span class="event-info">
            <span class="row who"
              ><b>{{ tx(people[a.author]) }}</b
              >{{
                a.reply ? t('回复了研究', 'replied') : t('发布了', 'shared') + ' ' + tx(types[a.study.kind])
              }}<time>{{ dateText(a.date) }}</time></span
            >
            <strong class="cut">{{ tx(a.study.title) }}</strong>
            <span v-if="a.reply" class="cut excerpt">{{ tx(a.study.replies[a.reply - 1].text) }}</span>
            <small class="row"
              ><i class="dot" :class="'s' + a.study.space"></i>{{ tx(names[a.study.space])
              }}<span>·</span> R{{ a.study.id }}</small
            >
          </span>
        </button>
        <button v-if="events.length > limit" class="more link" @click="limit += 8">
          {{ t('加载更多动态', 'More activity') }}<ChevronRight />
        </button>
      </section>
      <div class="stack">
        <section v-for="(list, i) in [important, questions]" :key="i" class="card picks">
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
          <div v-for="s in list.slice(0, 3)" :key="s.id" class="pick">
            <button @click="go('read/' + s.id)">
              <strong class="clamp">{{ tx(s.title) }}</strong>
              <small class="row"
                ><i class="dot" :class="'s' + s.space"></i>{{ tx(names[s.space]) }} · R{{ s.id }}</small
              >
            </button>
            <button
              class="icon"
              :class="{ chosen: stars.includes(s.id) }"
              :aria-label="t('切换收藏', 'Toggle saved')"
              @click="toggleStar(s.id)"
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
.more {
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
