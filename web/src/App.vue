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
  CircleCheck,
  Star,
  LockKeyhole,
} from '@lucide/vue'
import {
  api,
  setCredential,
  type Activity,
  type BrowserSession,
  type Page,
  type Session,
  type Workspace,
} from './api'
import {
  en,
  t,
  dark,
  route,
  page,
  viewName,
  space,
  shared,
  personal,
  current,
  names,
  go,
  overlay,
  drawer,
  notice,
  searchHere,
  saved,
  toast,
  session,
  workspace,
  sync,
  graphPath,
  studyPath,
  record,
  failure,
  requestError,
  dateText,
} from './state'
import Overview from './Overview.vue'
import Library from './Library.vue'
import Login from './Login.vue'

const Graph = defineAsyncComponent(() => import('./Graph.vue'))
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
const incoming = ref(false)
const sessions = ref<BrowserSession[]>([])
const updates = ref<Page<Activity>>({ items: [] })
const loading = ref(true)
const connectionError = ref('')
const refresh = ref(0)
const activityRevision = ref(0)
const libraryRoute = ref('')
const graphSpace = computed(() => current.value ?? shared.value[0] ?? personal.value)
const nickname = computed(() => graphSpace.value?.nickname || workspace.value?.project_name || '')
const privateScope = computed(() => (current.value?.private ? '?space=' + space.value : ''))
const unread = computed(() =>
  current.value?.private ? current.value.unread : (workspace.value?.unread ?? 0)
)
let stopEvents: (() => void) | undefined
let request = 0
function reset() {
  setCredential(0)
  request++
  pause()
  drawer.value = false
  overlay.value = ''
  workspace.value = undefined
  sessions.value = []
  updates.value = { items: [] }
  incoming.value = false
}
async function refreshWorkspace() {
  const id = ++request
  const next = await api<Workspace>('workspace')
  if (id !== request) return
  const previous = workspace.value
  if (previous && previous.credential_id !== next.credential_id) {
    location.reload()
    return
  }
  if (previous?.spaces.some((s) => !next.spaces.some((n) => n.id === s.id))) {
    refresh.value++
    overlay.value = ''
    updates.value = { items: [] }
  }
  setCredential(next.credential_id)
  workspace.value = next
}
async function connect(signedIn = false) {
  // Strip the one-time code before any navigation or network request.
  const login = location.hash.startsWith('#login=') ? new URLSearchParams(location.hash.slice(1)) : null
  if (login) {
    const next = login.get('next') || ''
    history.replaceState(
      null,
      '',
      '#' + (/^\/space\/\d+(?:\/graph|\/record\/\d+(?:\/reply\/\d+)?)?$/.test(next) ? next : '/home')
    )
  }
  sync()
  loading.value = true
  connectionError.value = ''
  reset()
  try {
    session.value = await api<Session>('session')
    if (login) {
      try {
        await api('session', 'POST', { code: login.get('login') })
      } catch (e) {
        toast(requestError(e, t('临时登录失败，请通过 CLI 重新打开。', 'Temporary sign-in failed. Open a new link from the CLI.')))
        return
      }
    } else if (!session.value.authenticated) {
      if (signedIn) connectionError.value = t(
        '令牌验证成功，但浏览器未保留会话。请允许本站使用 Cookie 后重试。',
        'The token was accepted but the session was lost. Allow cookies for this site and retry.'
      )
      return
    }
    await refreshWorkspace()
    if (!workspace.value) return
    subscribe()
  } catch (e) {
    connectionError.value = requestError(e, signedIn || session.value?.authenticated || login
      ? t('登录后无法加载工作区，请重试。', 'Could not load your workspace after sign-in. Please retry.')
      : t('无法检查登录状态，请重试。', 'Could not check your session. Please retry.'))
  } finally {
    loading.value = false
  }
}
async function onEvent(check = false) {
  if (!workspace.value) return
  try {
    await refreshWorkspace()
    if (!workspace.value) return
    if (check) {
      // Another tab may have replaced the session cookie.
      subscribe()
    } else {
      if (page.value === 'home') activityRevision.value++
      incoming.value = true
    }
  } catch (error) {
    failure(error)
  }
}

function subscribe() {
  stopEvents?.()
  if ('SharedWorker' in window) {
    try {
      const worker = new SharedWorker(new URL('./events.ts', import.meta.url), { type: 'module' })
      worker.port.onmessage = (e) => {
        if (e.data === 'closed') refreshWorkspace().catch(failure)
        else onEvent(e.data === 'check')
      }
      worker.onerror = () => {
        stopEvents?.()
        followVisibleTab()
      }
      stopEvents = () => {
        worker.onerror = null
        worker.port.onmessage = null
        worker.port.postMessage('close')
        worker.port.close()
      }
      return
    } catch {
      // Some browsers expose SharedWorker but block it in private browsing.
    }
  }
  followVisibleTab()
}

function followVisibleTab() {
  let source: EventSource | undefined
  function follow(event?: Event) {
    source?.close()
    if (document.hidden) return
    if (event) refreshWorkspace().catch(failure)
    source = new EventSource('/v1/web/events')
    source.onmessage = () => onEvent()
    source.addEventListener('revoked', expired)
    source.onerror = () => {
      if (source?.readyState === EventSource.CLOSED) refreshWorkspace().catch(failure)
    }
  }
  follow()
  document.addEventListener('visibilitychange', follow)
  stopEvents = () => {
    source?.close()
    document.removeEventListener('visibilitychange', follow)
  }
}

function pause() {
  stopEvents?.()
  stopEvents = undefined
}
function resume(e: PageTransitionEvent) {
  if (e.persisted && workspace.value) onEvent(true)
}
window.addEventListener('pagehide', pause)
window.addEventListener('pageshow', resume)

function expired() {
  reset()
  toast(t('登录已失效，请重新登录。', 'Session expired. Sign in again.'))
}
function sessionTime(timestamp: number) {
  return new Date(timestamp * 1000).toLocaleString(en.value ? 'en' : 'zh-CN')
}
async function logout(target = '') {
  try {
    await api(target ? 'sessions/' + target : 'session', 'DELETE')
    if (target) await loadSessions()
    else {
      reset()
      go('home')
    }
  } catch (error) {
    failure(error)
  }
}
async function loadSessions() {
  sessions.value = []
  const result = await api<Page<BrowserSession>>('sessions')
  if (overlay.value === 'profile') sessions.value = result.items
}
async function loadUpdates(offset = 0) {
  try {
    const result = await api<Page<Activity>>(
      'activity?filter=unread&offset=' + offset + privateScope.value.replace('?', '&')
    )
    if (overlay.value !== 'updates') return
    if (offset) result.items = updates.value.items.concat(result.items)
    updates.value = result
    incoming.value = false
  } catch (error) {
    failure(error)
  }
}
async function markAllRead() {
  try {
    await api('seen' + privateScope.value, 'PUT', {})
    updates.value = { items: [] }
    await refreshWorkspace()
    toast(t('网页动态已读', 'Web activity marked as read'))
  } catch (error) {
    failure(error)
  }
}

window.addEventListener('session-expired', expired)
onUnmounted(() => {
  pause()
  window.removeEventListener('pagehide', pause)
  window.removeEventListener('pageshow', resume)
  window.removeEventListener('session-expired', expired)
})
function shortcut(e: KeyboardEvent) {
  if (
    !document.querySelector('dialog[open]') &&
    (e.ctrlKey || e.metaKey) &&
    e.key.toLowerCase() === 'k' &&
    workspace.value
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
  document.title = (workspace.value ? viewName.value : t('登录', 'Sign in')) + ' · Stellaweft'
})
let listY = 0
watch(route, (current, old) => {
  if (page.value === 'read') {
    if (!old.includes('/record/')) {
      listY = main.value?.scrollTop ?? 0
      if (old.includes('graph') || old === 'home') libraryRoute.value = ''
    }
  } else {
    const back = old.includes('/record/') && libraryRoute.value === current
    libraryRoute.value = current
    nextTick(() => main.value?.scrollTo(0, back ? listY : 0))
  }
})

watch(
  overlay,
  (v) => {
    if (!v) return dialog.value?.close()
    dialog.value?.showModal()
    if (v === 'profile') loadSessions().catch(failure)
    if (v === 'updates') {
      updates.value = { items: [] }
      loadUpdates()
    }
  },
  { flush: 'post' }
)
connect()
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
  <div class="empty" v-if="loading">{{ t('正在连接…', 'Connecting…') }}</div>
  <div class="empty" v-else-if="connectionError" role="alert">
    {{ connectionError }}
    <button class="link" @click="connect()">{{ t('重试', 'Try again') }}</button>
  </div>
  <Login v-else-if="!workspace" @signed-in="connect(true)" />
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
            ><b>{{ workspace.project_name }}</b
            ><small>{{ workspace.owner ? 'Owner' : 'Guest' }}</small></span
          ><ChevronsUpDown :size="15" />
        </button>
        <nav>
          <button
            v-for="[key, icon, label] in nav"
            :key="key"
            :class="{ active: page === key }"
            :disabled="key === 'graph' && !graphSpace"
            @click="go(key === 'graph' && graphSpace ? graphPath(graphSpace.id) : key)"
          >
            <component :is="icon" />{{ label }}
          </button>
        </nav>
        <h4>{{ t('共享空间', 'Shared spaces') }}</h4>
        <nav>
          <button
            v-for="s in shared"
            :key="s.id"
            :class="{ active: space === s.id }"
            @click="go('space/' + s.id)"
          >
            <i class="dot" :class="'s' + (((s.id - 1) % 3) + 1)"></i><span class="cut">{{ s.name }}</span>
            <span class="count" v-if="s.unread">{{ s.unread }}</span>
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
          <button :class="{ active: page === 'resolved' }" @click="go('resolved')">
            <CircleCheck />{{ t('已解决问题', 'Resolved questions') }}
          </button>
          <button v-if="personal" :class="{ active: current?.private }" @click="go('space/' + personal.id)">
            <LockKeyhole />{{ t('私有研究', 'Private research') }}
            <span class="count" v-if="personal.unread">{{ personal.unread }}</span>
          </button>
        </nav>
      </div>
      <button class="account" @click="overlay = 'profile'">
        <span class="avatar a0">{{ nickname[0] }}</span>
        <span
          ><b>{{ nickname }}</b> <small>{{ t('设备', 'Device') }} #{{ workspace.credential_id }}</small></span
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
        <button class="crumb" @click="current ? go('space/' + space) : go('home')">{{ viewName }}</button>
        <template v-if="page === 'read'"
          ><ChevronRight :size="14" /><b>R{{ record }}</b></template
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
        <button class="icon bell" :aria-label="t('新动态', 'Updates')" @click="overlay = 'updates'">
          <Bell /><i v-if="unread || incoming"></i>
        </button>
      </header>
      <button v-if="incoming" class="incoming" @click="overlay = 'updates'">
        <Radio :size="16" />{{ t('有新的研究动态 · 查看', 'New activity · View') }}
      </button>
      <main ref="main" :class="{ reading: page === 'read' }">
        <div class="empty" v-if="route.startsWith('space/') && !current">
          {{ t('该空间不可访问。', 'This space is unavailable.') }}
          <button class="link" @click="go('home')">{{ t('返回概览', 'Overview') }}</button>
        </div>
        <Overview v-else-if="page === 'home'" :key="refresh" :revision="activityRevision" />
        <Graph v-else-if="page === 'graph'" :key="route" />
        <template v-else>
          <Library
            v-if="libraryRoute && !['home', 'graph'].includes(libraryRoute)"
            v-show="page !== 'read'"
            :key="libraryRoute + '-' + refresh"
          />
          <Reader v-if="page === 'read'" :key="route" @seen="refreshWorkspace().catch(failure)" />
        </template>
      </main>
    </section>
    <dialog ref="dialog" class="floating" @cancel="overlay = ''" @click.self="overlay = ''">
      <div class="dialogbody">
        <button class="icon close" aria-label="Close" @click="overlay = ''"><X /></button>
        <template v-if="overlay === 'profile'">
          <h2>{{ workspace.project_name }}</h2>
          <p>
            {{ nickname }} · {{ workspace.owner ? 'Owner' : 'Guest' }} · {{ t('设备', 'Device') }} #{{
              workspace.credential_id
            }}
          </p>
          <h3>{{ t('网页登录会话', 'Browser sessions') }}</h3>
          <p>
            {{
              t(
                '仅管理此设备凭证的网页会话。退出网页不会影响 Agent。',
                'Only web sessions for this credential are shown. Signing out does not disconnect the Agent.'
              )
            }}
          </p>
          <section v-for="s in sessions" :key="s.id" class="session-row">
            <div class="between">
              <b>{{ s.browser }} · {{ s.os }}</b>
              <small v-if="s.current">{{ t('当前浏览器', 'Current browser') }}</small>
              <button v-else class="link" @click="logout(String(s.id))">{{ t('退出', 'Sign out') }}</button>
            </div>
            <small
              >{{ t('登录', 'Signed in') }} · {{ sessionTime(s.created) }}<br />
              {{ t('最近活动', 'Last active') }} · {{ sessionTime(s.active) }}<br />
              {{ t('过期时间', 'Expires') }} · {{ sessionTime(s.expires) }}
            </small>
          </section>
          <button v-if="sessions.length > 1" class="option" @click="logout('others')">
            {{ t('退出其他网页会话', 'Sign out other browsers') }}
          </button>
          <button class="option" @click="logout()"><LogOut />{{ t('退出当前登录', 'Sign out') }}</button>
        </template>
        <template v-else-if="overlay === 'spaces'">
          <h2>{{ t('共享空间', 'Shared spaces') }}</h2>
          <button class="option" v-for="s in shared" :key="s.id" @click="go('space/' + s.id)">
            <i class="dot" :class="'s' + (((s.id - 1) % 3) + 1)"></i>{{ s.name }}<ChevronRight />
          </button>
        </template>
        <template v-else-if="overlay === 'updates'">
          <h2>
            {{ privateScope ? t('私有研究动态', 'Private activity') : t('共享空间动态', 'Shared activity') }}
          </h2>
          <p>
            {{ t('仅记录网页阅读状态，不影响 Agent。', 'Web reading status is independent of your Agent.') }}
          </p>
          <button
            v-for="a in updates.items"
            :key="studyPath(a.study, a.reply?.id)"
            class="update"
            @click="go(studyPath(a.study, a.reply?.id))"
          >
            <small
              >{{ names[a.study.space] }} · {{ dateText((a.reply || a.study).date) }} ·
              {{ a.reply ? t('回复', 'Reply') : a.study.author }}</small
            >
            <b>{{ a.study.title }}</b>
          </button>
          <button class="link" v-if="updates.next_offset" @click="loadUpdates(updates.next_offset)">
            {{ t('查看更多', 'Show more') }}
          </button>
          <p v-if="!unread">{{ t('已读完所有动态', 'You’re up to date') }}</p>
          <button v-else class="soft" @click="markAllRead">
            {{ t('全部标为网页已读', 'Mark all read on web') }}
          </button>
        </template>
      </div>
    </dialog>
  </div>
  <div class="toast" role="status" v-if="notice">{{ notice }}</div>
</template>

<style scoped>
.session-row {
  padding: 10px 0;
  border-top: 1px solid var(--border);
}
.project b,
.account b {
  overflow-wrap: anywhere;
}
</style>
