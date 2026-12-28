<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { ArrowRight, ChevronDown, ChevronUp, Expand, Network, Minus, Plus, RotateCcw } from '@lucide/vue'
import { forceSimulation, forceCollide, forceLink, forceX, forceY, forceManyBody } from 'd3-force'
import { api, params, type Study, type Topic } from './api'
import {
  space,
  spaces,
  go,
  types,
  states,
  t,
  tx,
  graphPath,
  studyPath,
  route,
  workspace,
  failure,
} from './state'

const props = defineProps<{ focus?: Study }>()
const sid = space.value
const local = !!props.focus
const selected = ref(props.focus?.id ?? Number(route.value.split('/')[3]))
const collapsed = ref(false)
const canvas = ref<SVGSVGElement>()
const width = ref(640)
const height = ref(250)
const nodes = ref<Study[]>([])
const topics = ref<Topic[]>([])
const topic = ref(0)
const limit = ref(workspace.value!.graph_default_nodes)
const truncated = ref(false)
const busy = ref(true)
const failed = ref(false)
const current = computed(() => nodes.value.find((s) => s.id === selected.value) ?? nodes.value[0])
const captions = computed(() => !local && width.value >= 900)
const radius = computed(() =>
  nodes.value.length > 30 ? 20 : captions.value ? Math.min(36, Math.round(width.value / 36)) : 25
)
const marker = local ? 'ref-local' : 'ref-space'
const observer = new ResizeObserver(([entry]) => {
  width.value = entry.contentRect.width
  height.value = entry.contentRect.height
})
onMounted(() => {
  if (!local && canvas.value) observer.observe(canvas.value)
})
onUnmounted(() => observer.disconnect())

watch(
  [topic, limit],
  async (_, __, onCleanup) => {
    const controller = new AbortController()
    onCleanup(() => controller.abort())
    busy.value = true
    failed.value = false
    try {
      const query = params({
        space: sid,
        topic: topic.value || undefined,
        limit: limit.value,
        focus: props.focus?.id,
      })
      const result = await api<{ items: Study[]; topics: Topic[]; truncated: boolean }>(
        'graph?' + query,
        'GET',
        undefined,
        controller.signal
      )
      nodes.value = result.items
      topics.value = result.topics
      truncated.value = result.truncated
    } catch (error) {
      if (!controller.signal.aborted) {
        failed.value = true
        nodes.value = []
        failure(error)
      }
    } finally {
      if (!controller.signal.aborted) busy.value = false
    }
  },
  { immediate: true }
)

type Point = { s: Study; x: number; y: number }
const points = ref<Point[]>([])
const scale = ref(1)
const x = ref(0)
const y = ref(0)
const links = computed(() => {
  const ids = new Set(nodes.value.map((s) => s.id))
  return nodes.value.flatMap((s) => {
    const refs = new Set(s.refs)
    if (s.replacedBy) refs.add(s.replacedBy)
    return [...refs]
      .filter((id) => ids.has(id) && id !== s.id)
      .map((id) => ({
        source: s.id,
        target: id,
        correction: s.replacedBy === id,
      }))
  })
})
const related = computed(() =>
  links.value.filter((e) => e.source === current.value?.id || e.target === current.value?.id)
)

function layout() {
  const w = width.value,
    h = height.value
  if (!w || !h || !nodes.value.length) {
    points.value = []
    return
  }
  const count = nodes.value.length
  const inset = captions.value ? 120 : 45
  const r = radius.value
  const graphSize = Math.sqrt(count) * r * 3.5
  const gw = Math.max(w, graphSize),
    gh = Math.max(h, graphSize * 0.68)
  const initial = nodes.value.map((s, i) => {
    const angle = ((i - 1) * 2 * Math.PI) / Math.max(count - 1, 1)
    const center = !i && count !== 2
    const dx = count === 2 ? (i ? 0.56 : -0.56) : Math.cos(angle)
    const dy = count === 2 ? (i ? 0.45 : -0.45) : Math.sin(angle)
    return {
      s,
      x: gw / 2 + (center ? 0 : dx * (gw / 2 - inset)),
      y: gh / 2 + (center ? 0 : dy * (gh / 2 - 55)),
    }
  })
  // D3 mutates its input. Keep positions local to this graph and leave API results intact.
  const anchor = count <= 10 ? 0.28 : 0.05
  const simulation = forceSimulation(initial)
    .force('x', forceX<Point>((p) => p.x).strength(anchor))
    .force('y', forceY<Point>((p) => p.y).strength(anchor))
    .force('charge', forceManyBody().strength(-200))
    .force(
      'link',
      forceLink<Point, { source: number | Point; target: number | Point }>(links.value.map((l) => ({ ...l })))
        .id((p) => p.s.id)
        .distance(r * 5)
        .strength(count <= 10 ? 0.045 : 0.3)
    )
    .force('spacing', forceCollide(r + 12))
    .stop()
  simulation.tick(90)
  const ratio = Math.min(w / gw, h / gh)
  for (const p of initial) {
    // Reserve space under the floating card only in the upper half of the graph
    const card = captions.value && p.y < gh / 2 ? 312 / ratio : 0
    p.x = inset + Math.max(0, Math.min(1, (p.x - inset) / (gw - 2 * inset))) * (gw - inset * 2 - card)
    p.y = Math.max(r + 12, Math.min(gh - r - (captions.value ? 44 : 12), p.y))
  }
  scale.value = ratio
  x.value = (w - gw * scale.value) / 2
  y.value = (h - gh * scale.value) / 2
  points.value = initial
}
watch([width, height, nodes], layout)
const edges = computed(() => {
  const byID = new Map(points.value.map((p) => [p.s.id, p]))
  return links.value.flatMap((link) => {
    const a = byID.get(link.source),
      b = byID.get(link.target)
    if (!a || !b) return []
    const dx = b.x - a.x,
      dy = b.y - a.y
    const len = Math.hypot(dx, dy) || 1
    const bend = len > 250 ? 0.09 : 0.04
    const end = (radius.value + 3) / len
    return [
      {
        ...link,
        path: [
          'M',
          a.x,
          a.y,
          'Q',
          (a.x + b.x) / 2 - dy * bend,
          (a.y + b.y) / 2 + dx * bend,
          b.x - end * dx,
          b.y - end * dy,
        ].join(' '),
      },
    ]
  })
})

let drag: { id: number; startX: number; startY: number; point?: Point } | undefined
let moved = false
function start(event: PointerEvent, point?: Point) {
  if (event.button !== 0 || local) return
  const target = event.currentTarget as Element
  target.setPointerCapture(event.pointerId)
  moved = false
  drag = { id: event.pointerId, startX: event.clientX, startY: event.clientY, point }
}
function move(event: PointerEvent) {
  if (event.pointerId !== drag?.id || !drag) return
  const dx = event.clientX - drag.startX,
    dy = event.clientY - drag.startY
  if (!moved && Math.hypot(dx, dy) < 3) return
  moved = true
  if (drag.point) {
    drag.point.x += dx / scale.value
    drag.point.y += dy / scale.value
  } else {
    x.value += dx
    y.value += dy
  }
  drag.startX = event.clientX
  drag.startY = event.clientY
}
function zoom(factor: number, cx = width.value / 2, cy = height.value / 2) {
  const next = Math.max(0.08, Math.min(5, scale.value * factor))
  x.value = cx - ((cx - x.value) * next) / scale.value
  y.value = cy - ((cy - y.value) * next) / scale.value
  scale.value = next
}
function wheel(event: WheelEvent) {
  if (local || !canvas.value) return
  event.preventDefault()
  const rect = canvas.value.getBoundingClientRect()
  zoom(event.deltaY < 0 ? 1.12 : 1 / 1.12, event.clientX - rect.left, event.clientY - rect.top)
}
function selectStudy(id: number) {
  selected.value = id
  collapsed.value = false
}
</script>
<template>
  <div :class="local ? 'local' : 'full'">
    <div class="between graphhead">
      <h2 v-if="local" class="row"><Network />{{ t('关联研究', 'Related studies') }}</h2>
      <h1 v-else>{{ t('关系图谱', 'Research graph') }}</h1>
      <button v-if="local" class="link" @click="go(graphPath(sid, current?.id))">
        <Expand />{{ t('完整图谱', 'Full graph') }}
      </button>
      <div class="row controls" v-else>
        <select v-model="topic" :aria-label="t('主题', 'Topic')">
          <option :value="0">{{ t('全部主题', 'All topics') }}</option>
          <option v-for="item in topics" :key="item.id" :value="item.id">{{ item.name }}</option>
        </select>
        <select
          :value="sid"
          :aria-label="t('空间', 'Space')"
          @change="go(graphPath(Number(($event.target as HTMLSelectElement).value)))"
        >
          <option v-for="s in spaces" :value="s.id" :key="s.id">{{ s.name }}</option>
        </select>
      </div>
    </div>
    <div class="graphbody card">
      <div class="sky">
        <div v-if="!local" class="graph-tools">
          <button @click="zoom(1.25)" :title="t('放大', 'Zoom in')"><Plus /></button>
          <button @click="zoom(0.8)" :title="t('缩小', 'Zoom out')"><Minus /></button>
          <button @click="layout" :title="t('重置布局', 'Reset layout')"><RotateCcw /></button>
          <span>{{ nodes.length }}{{ truncated ? '+' : '' }} {{ t('个节点', 'nodes') }}</span>
          <button
            v-if="truncated && limit < workspace!.graph_max_nodes"
            @click="limit = Math.min(limit * 2, workspace!.graph_max_nodes)"
            class="more"
          >
            {{ t('更多', 'More') }}
          </button>
        </div>
        <span v-if="!nodes.length" class="empty">
          {{
            busy
              ? t('加载中…', 'Loading…')
              : failed
                ? t('加载失败', 'Could not load')
                : t('暂无研究', 'No studies yet')
          }}
        </span>
        <svg
          ref="canvas"
          @pointerdown="start($event)"
          @pointermove="move"
          @pointerup="drag = undefined"
          @pointercancel="drag = undefined"
          @wheel="wheel"
          :viewBox="local ? '0 0 640 250' : undefined"
          :aria-label="t('选择研究节点', 'Select a study')"
        >
          <defs>
            <marker :id="marker" markerWidth="8" markerHeight="8" refX="7" refY="4" orient="auto">
              <path d="M0 0 L8 4 L0 8Z" fill="#bcb5ff" />
            </marker>
          </defs>
          <circle
            v-for="i in local ? 130 : Math.round((width * height) / 3400)"
            :key="i"
            :cx="(i * 169.9) % width"
            :cy="(i * i * 39.91) % height"
            :r="0.4 + (i % 4) * 0.3"
            fill="#cfcaff"
            opacity=".47"
          />
          <g v-if="current" :transform="'translate(' + x + ' ' + y + ') scale(' + scale + ')'">
            <path
              v-for="e in edges"
              :key="e.source + '-' + e.target"
              :d="e.path"
              :stroke="e.correction ? '#ffca84' : '#bcb5ff'"
              :stroke-dasharray="e.correction ? '6 4' : ''"
              fill="none"
              :opacity="e.source === current.id || e.target === current.id ? 1 : 0.3"
              :marker-end="'url(#' + marker + ')'"
            />
            <g
              v-for="p in points"
              @pointerdown.stop="start($event, p)"
              :key="p.s.id"
              :transform="'translate(' + p.x + ' ' + p.y + ')'"
              role="button"
              :aria-label="'R' + p.s.id + ' ' + p.s.title"
              tabindex="0"
              @click="!moved && selectStudy(p.s.id)"
              @dblclick="!moved && go(studyPath(p.s))"
              @keydown.enter="selectStudy(p.s.id)"
              @keydown.space.prevent="selectStudy(p.s.id)"
            >
              <title>{{ p.s.title }}</title>
              <circle :r="radius + 8" fill="#b4a1ff" :opacity="p.s.id === current.id ? 0.34 : 0.08" />
              <circle
                :r="radius"
                :fill="p.s.id === current.id ? '#7965dc' : '#30305b'"
                :stroke="p.s.id === current.id ? 'white' : '#968ad3'"
              />
              <text fill="white" text-anchor="middle" y="5" :font-size="Math.round(radius * 0.6)">
                R{{ p.s.id }}
              </text>
              <foreignObject
                v-if="captions && (nodes.length < 12 || scale >= 1.4 || p.s.id === current.id)"
                x="-110"
                :y="radius + 13"
                width="220"
                height="26"
              >
                <div class="caption">{{ p.s.title }}</div>
              </foreignObject>
            </g>
          </g>
        </svg>
        <div class="legend">
          {{ t('实线 → 引用　 虚线 ⇢ 修正为', 'Solid → cites    Dashed ⇢ superseded by') }}
        </div>
      </div>
      <section v-if="current" :class="{ collapsed }">
        <button
          v-if="!local"
          class="icon toggle"
          :aria-expanded="!collapsed"
          :aria-label="collapsed ? t('展开详情', 'Expand details') : t('收起详情', 'Collapse details')"
          @click="collapsed = !collapsed"
        >
          <ChevronDown v-if="collapsed" /><ChevronUp v-else />
        </button>
        <small>R{{ current.id }} · {{ tx(types[current.kind]) }} · {{ tx(states[current.status]) }}</small>
        <template v-if="!collapsed">
          <h3>{{ current.title }}</h3>
          <p>{{ current.summary }}</p>
          <button class="primary" v-if="focus?.id !== current.id" @click="go(studyPath(current))">
            {{ t('阅读研究', 'Read study') }}<ArrowRight />
          </button>
          <div v-if="related.length" class="relations">
            <button
              v-for="e in related"
              :key="e.source + '_' + e.target"
              @click="selected = e.source === current.id ? e.target : e.source"
            >
              {{
                e.correction
                  ? e.source === current.id
                    ? t('修正为', 'Superseded by')
                    : t('修正了', 'Corrects')
                  : e.source === current.id
                    ? t('引用', 'Cites')
                    : t('被引用于', 'Cited by')
              }}
              R{{ e.source === current.id ? e.target : e.source }}
            </button>
          </div>
        </template>
      </section>
    </div>
  </div>
</template>
<style scoped>
.graphhead,
.controls {
  flex-wrap: wrap;
}
.controls select {
  max-width: 44vw;
}
.full .sky > svg {
  touch-action: none;
  cursor: grab;
  user-select: none;
}
.graph-tools {
  position: absolute;
  z-index: 1;
  top: 12px;
  left: 12px;
  display: flex;
  align-items: center;
  gap: 2px;
  font-size: 12px;
  background: #151633c7;
  border-radius: 10px;
  padding: 3px 8px 3px 3px;
}
.graph-tools button {
  height: 30px;
  min-width: 30px;
  border-radius: 7px;
}
.graph-tools button:hover {
  background: #565289;
  color: white;
}
.graph-tools span,
.more {
  margin-left: 5px;
}
.legend,
.caption {
  pointer-events: none;
}
.graphbody section {
  overflow-wrap: anywhere;
}

select {
  background: var(--paper);
  padding: 8px 14px;
  border: 1px solid var(--border);
  border-radius: 8px;
}
.graphbody {
  margin-top: 20px;
  overflow: hidden;
}
.sky {
  display: grid;
  align-content: center;
  position: relative;
  color: #d7d4ff;
}
.sky > svg {
  width: 100%;
  height: auto;
  stroke-width: 1.4;
  margin-bottom: 26px;
}
g[role='button'] {
  cursor: pointer;
}
g[role='button']:hover circle,
g[role='button']:focus circle {
  stroke: white;
}
.legend {
  position: absolute;
  bottom: 12px;
  left: 18px;
  font-size: 12px;
}
section {
  padding: 26px;
}
h3 {
  font-size: 19px;
  margin: 12px 0;
}
p {
  line-height: 1.8;
  color: var(--sub);
  margin: 12px 0 18px;
}
.relations {
  display: flex;
  gap: 9px;
  flex-wrap: wrap;
  margin-top: 18px;
}
.relations button {
  padding: 4px 9px;
  color: var(--accent);
  background: var(--tint);
  border-radius: 5px;
  font-size: 13px;
}
.local {
  margin: 35px 0;
}
.local .graphbody {
  display: block;
}
.local section {
  padding: 16px 20px;
}
.local h3 {
  font-size: 16px;
  margin-bottom: 4px;
}
.local p {
  display: none;
}
.local .sky,
.full .graphbody {
  background: radial-gradient(ellipse at 60% 30%, #39346e, #171832 80%);
}
.full {
  height: 100%;
  display: flex;
  flex-direction: column;
  padding: 16px 20px 20px;
  container-type: size;
}
.full .graphbody {
  position: relative;
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 470px;
  margin-top: 14px;
}
.full .sky {
  flex: 1;
  min-height: 0;
}
.full .sky > svg {
  position: absolute;
  inset: 0 0 32px;
  width: 100%;
  height: calc(100% - 32px);
  margin: 0;
}
.caption {
  text-align: center;
  color: #f2f0ff;
  text-shadow:
    0 1px 3px #13132e,
    0 0 5px #171832;
  background: radial-gradient(ellipse, #222144d9, transparent 75%);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.full section {
  position: absolute;
  top: 16px;
  right: 16px;
  width: 294px;
  max-height: calc(48% - 30px);
  overflow: auto;
  padding: 18px;
  background: var(--paper);
  border-radius: 14px;
  box-shadow: 0 10px 28px #0a092c33;
}
.full section.collapsed {
  width: fit-content;
  padding: 12px 16px;
}
.toggle {
  float: right;
  margin: -6px -7px 0 10px;
}
.full h3 {
  font-size: 17px;
  margin: 10px 0;
}
.full p {
  line-height: 1.6;
  margin: 10px 0 14px;
}
.full .relations {
  margin-top: 14px;
}
@container (max-height: 715px) {
  .full section {
    padding: 12px 16px;
  }
  .full h3,
  .full p {
    margin: 6px 0;
  }
  .full .relations {
    margin-top: 9px;
  }
}
@container (max-width: 901px) {
  .full .graphbody {
    min-height: 560px;
  }
  .full section {
    position: relative;
    inset: auto;
    margin: 0 10px 10px;
    width: auto;
    max-height: 38%;
    padding: 14px;
  }
  .full section.collapsed {
    align-self: flex-end;
  }
}
@media (max-width: 650px) {
  .full {
    padding: 12px;
  }
}
@media (max-width: 560px) {
  .local .sky {
    overflow-x: auto;
  }
  .local .sky > svg {
    min-width: 355px;
  }
  .legend {
    font-size: 11px;
  }
}
</style>
