<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, onUnmounted, ref, watch, watchEffect } from 'vue'
import {
  LayoutDashboard,
  LibraryBig,
  Bookmark,
  History,
  Network,
  ChevronsUpDown,
  ChevronRight,
  PanelLeft,
  Menu,
  Search,
  Bell,
  Moon,
  Sun,
  X,
  Radio,
  LogOut,
  Settings2,
  CircleHelp,
  Star,
  LockKeyhole,
  Check,
} from '@lucide/vue'
import {
  device,
  en,
  t,
  tx,
  dark,
  route,
  page,
  viewName,
  space,
  spaces,
  names,
  people,
  go,
  login,
  guest,
  overlay,
  drawer,
  notice,
  searchHere,
  unread,
  activity,
  book,
  saved,
  selected,
  toast,
  sampleReply,
} from './state'
import Overview from './Overview.vue'
import Library from './Library.vue'
import Graph from './Graph.vue'
import Login from './Login.vue'

const Reader = defineAsyncComponent(() => import('./Reader.vue'))
const compact = saved('compact', false)
const nav = computed(
  () =>
    [
      ['home', LayoutDashboard, t('研究概览', 'Overview')],
      ['library', LibraryBig, t('全部研究', 'All research')],
      ['graph', Network, t('关系图谱', 'Graph')],
      ['saved', Bookmark, t('我的收藏', 'Saved')],
      ['recent', History, t('阅读历史', 'History')],
    ] as const
)
const dialog = ref<HTMLDialogElement>()
const main = ref<HTMLElement>()
const libraryRoute = ref(route.value)
const incoming = ref(false)
function openUpdates() {
  overlay.value = 'updates'
  incoming.value = false
}
function markAllRead() {
  book.value.seen = activity.value.map((a) => a.id)
  toast(t('网页动态已读', 'Web activity marked as read'))
}
function simulate() {
  overlay.value = ''
  sampleReply.value = !sampleReply.value
  incoming.value = sampleReply.value
  if (!sampleReply.value) book.value.seen = book.value.seen.filter((key) => key !== '128-3')
}
function shortcut(e: KeyboardEvent) {
  if (
    !document.querySelector('dialog[open]') &&
    (e.ctrlKey || e.metaKey) &&
    e.key.toLowerCase() === 'k' &&
    device.value
  ) {
    e.preventDefault()
    searchHere()
  }
  if (e.key === 'Escape') drawer.value = false
}
window.addEventListener('keydown', shortcut)
onUnmounted(() => window.removeEventListener('keydown', shortcut))
watchEffect(() => {
  document.documentElement.lang = en.value ? 'en' : 'zh-CN'
  document.documentElement.classList.toggle('night', dark.value)
  document.title = (device.value ? viewName.value : t('登录', 'Sign in')) + ' · Stellaweft'
})
let listY = 0
watch(route, (current, old) => {
  if (page.value === 'read') {
    if (!old.startsWith('read/')) listY = main.value?.scrollTop ?? 0
  } else {
    const back = old.startsWith('read/') && libraryRoute.value === current
    libraryRoute.value = current
    nextTick(() => main.value?.scrollTo(0, back ? listY : 0))
  }
})
watch(device, () => (incoming.value = false))
watch(
  overlay,
  (v) => {
    if (v) dialog.value?.showModal()
    else dialog.value?.close()
  },
  { flush: 'post' }
)
</script>

<template>
  <svg class="defs" aria-hidden="true">
    <defs>
      <symbol id="brand" viewBox="0 0 40 40" fill="none" stroke="currentColor">
        <ellipse
          v-for="a in [22, 82, 142]"
          :key="a"
          cx="20"
          cy="20"
          rx="18"
          ry="7.8"
          :transform="'rotate(' + a + ' 20 20)'"
          stroke-width="1.9"
        />
        <path d="M20 11 Q21 19 29 20 Q21 21 20 29 Q19 21 11 20 Q19 19 20 11" fill="currentColor" />
      </symbol>
    </defs>
  </svg>
  <Login v-if="!device" />
  <div v-else class="shell" :class="{ compact, drawer }">
    <button v-if="drawer" class="scrim" @click="drawer = false" aria-label="Close"></button>
    <aside class="sidebar">
      <button class="brand" @click="go('home')">
        <svg><use href="#brand" /></svg> Stellaweft
      </button>
      <div class="navscroll">
        <button class="project" @click="overlay = 'profile'">
          <span class="tile">S</span
          ><span
            ><b>{{ t('星穹实验室', 'Astral Lab') }}</b
            ><small>{{ guest ? 'Guest' : 'Owner' }} · {{ t('演示项目', 'Demo') }}</small></span
          ><ChevronsUpDown :size="15" />
        </button>
        <nav>
          <button
            v-for="[key, icon, label] in nav"
            :key="key"
            :class="{ active: page === key }"
            @click="go(key === 'graph' ? 'graph/' + space : key)"
          >
            <component :is="icon" />{{ label }}
          </button>
        </nav>
        <h4>{{ t('共享空间', 'Shared spaces') }}</h4>
        <nav>
          <button
            v-for="id in spaces.filter(Boolean)"
            :key="id"
            :class="{ active: ['space', 'read'].includes(page) && space === id }"
            @click="go('space/' + id)"
          >
            <i class="dot" :class="'s' + id"></i>{{ tx(names[id]) }}
            <span class="count" v-if="unread.some((a) => a.study.space === id)">{{
              unread.filter((a) => a.study.space === id).length
            }}</span>
          </button>
        </nav>
        <h4>{{ t('快捷访问', 'Quick access') }}</h4>
        <nav>
          <button :class="{ active: page === 'important' }" @click="go('important')">
            <Star />{{ t('重要研究', 'Important') }}
          </button>
          <button :class="{ active: page === 'questions' }" @click="go('questions')">
            <CircleHelp />{{ t('待解决问题', 'Open questions') }}
          </button>
          <button v-if="!guest" :class="{ active: space === 0 && page !== 'graph' }" @click="go('space/0')">
            <LockKeyhole />{{ tx(names[0]) }}
          </button>
        </nav>
      </div>
      <button class="account" @click="overlay = 'profile'">
        <span class="avatar a0">{{ guest ? t('李', 'L') : t('张', 'Z') }}</span>
        <span
          ><b>{{ tx(people[guest ? 1 : 0]) }}</b
          ><small>{{ t('设备', 'Device') }} {{ device === 'owner2' ? 'B' : 'A' }}</small></span
        ><Settings2 :size="17" />
      </button>
    </aside>
    <section class="workspace">
      <header class="topbar">
        <button
          class="icon desktop"
          :aria-label="t('切换侧栏', 'Toggle sidebar')"
          @click="compact = !compact"
        >
          <PanelLeft />
        </button>
        <button class="icon mobile" aria-label="Menu" @click="drawer = true"><Menu /></button>
        <span class="divider"></span>
        <button class="crumb" @click="selected ? go('space/' + space) : go('home')">{{ viewName }}</button>
        <template v-if="selected"
          ><ChevronRight :size="14" /><b>R{{ selected.id }}</b></template
        >
        <button class="searchbar" @click="searchHere">
          <Search /><span>{{ t('搜索研究、回复…', 'Search studies, replies…') }}</span
          ><kbd>Ctrl K</kbd>
        </button>
        <button class="icon language" :title="t('切换语言', 'Language')" @click="en = !en">
          {{ en ? '中' : 'EN' }}
        </button>
        <button class="icon" :aria-label="t('切换主题', 'Theme')" @click="dark = !dark">
          <Sun v-if="dark" /><Moon v-else />
        </button>
        <button
          class="icon bell"
          :aria-label="t('新动态', 'Updates')"
          @click="openUpdates"
        >
          <Bell /><i v-if="unread.length || incoming"></i>
        </button>
      </header>
      <button
        v-if="incoming"
        class="incoming"
        @click="openUpdates"
      >
        <Radio :size="16" />{{ t('有新的研究动态 · 查看', 'New activity · View') }}
      </button>
      <main ref="main" :class="{ reading: page === 'read' }">
        <Overview v-if="page === 'home'" />
        <Graph v-else-if="page === 'graph'" :key="space" />
        <template v-else>
          <Library v-show="!selected" :key="libraryRoute + device" />
          <Reader v-if="selected" :key="route + '-' + device" :study="selected" />
        </template>
      </main>
    </section>
    <dialog ref="dialog" class="floating" @cancel="overlay = ''" @click.self="overlay = ''">
      <div class="dialogbody">
        <button class="icon close" aria-label="Close" @click="overlay = ''"><X /></button>
        <template v-if="overlay === 'profile'">
          <h2>{{ t('演示项目与设备', 'Demo project and device') }}</h2>
          <p>
            {{
              t(
                '同一项目的两台设备共享收藏，阅读进度分别保存。此原型只使用浏览器本地模拟数据。',
                'Both Owner devices share saved research with separate reading progress. Demo data stays in this browser.'
              )
            }}
          </p>
          <button v-for="id in ['owner', 'owner2', 'guest']" :key="id" class="option" @click="login(id)">
            {{ id === 'guest' ? 'Guest · ' + tx(people[1]) : 'Owner · ' + tx(people[0]) }} ·
            {{ t('设备', 'Device') }} {{ id === 'owner2' ? 'B' : 'A' }}<Check v-if="id === device" />
          </button>
          <button class="option" @click="simulate">
            <Radio />{{
              sampleReply
                ? t('重置模拟通知', 'Reset sample notification')
                : t('模拟更新通知', 'Simulate an update')
            }}
          </button>
          <button class="option" @click="login('')">
            <LogOut />{{ t('退出并查看登录页', 'Sign out and view login') }}
          </button>
        </template>
        <template v-else-if="overlay === 'spaces'">
          <h2>{{ t('共享空间', 'Shared spaces') }}</h2>
          <button class="option" v-for="id in spaces.filter(Boolean)" :key="id" @click="go('space/' + id)">
            <i class="dot" :class="'s' + id"></i>{{ tx(names[id]) }}<ChevronRight />
          </button>
        </template>
        <template v-else-if="overlay === 'updates'">
          <h2>{{ t('网页动态', 'Web activity') }}</h2>
          <p>
            {{ t('仅记录网页阅读状态，不影响 Agent。', 'Web reading status is independent of your Agent.') }}
          </p>
          <button
            v-for="a in unread"
            :key="a.id"
            class="update"
            @click="go('read/' + a.study.id + (a.reply ? '/' + a.reply : ''))"
          >
            <small
              >{{ tx(names[a.study.space]) }} · {{ a.date }} ·
              {{ a.reply ? t('回复', 'Reply') : tx(people[a.author]) }}</small
            >
            <b>{{ tx(a.study.title) }}</b>
          </button>
          <p v-if="!unread.length">{{ t('已读完所有动态', 'You’re up to date') }}</p>
          <button
            v-else
            class="soft"
            @click="markAllRead"
          >
            {{ t('全部标为网页已读', 'Mark all read on web') }}
          </button>
        </template>
      </div>
    </dialog>
  </div>
  <div class="toast" role="status" v-if="notice">{{ notice }}</div>
</template>
