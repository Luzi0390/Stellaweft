<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { ArrowRight, ChevronDown, ChevronUp, Expand, Network } from '@lucide/vue'
import type { Study } from './data'
import { space, spaces, visible, go, names, types, states, t, tx } from './state'

const props = defineProps<{ focus?: Study }>()
const all = computed(() => visible.value.filter((s) => s.space === space.value))
function links(s: Study) {
  return [...new Set([...s.refs, ...(s.replacedBy ? [s.replacedBy] : [])])]
}
const nodes = computed(() => {
  const f = props.focus
  return f
    ? [f, ...all.value.filter((s) => s.id !== f.id && (links(f).includes(s.id) || links(s).includes(f.id)))]
    : all.value
})
const selected = ref(props.focus?.id ?? Number(location.hash.split('/')[2]))
const current = computed(() => nodes.value.find((s) => s.id === selected.value) || nodes.value[0])
const local = computed(() => !!props.focus)
const collapsed = ref(false)
const canvas = ref<SVGSVGElement>()
const width = ref(640)
const height = ref(250)
const observer = new ResizeObserver(([entry]) => {
  width.value = entry.contentRect.width
  height.value = entry.contentRect.height
})
onMounted(() => {
  if (!local.value && canvas.value) observer.observe(canvas.value)
})
onUnmounted(() => observer.disconnect())

function selectStudy(id: number) {
  selected.value = id
  collapsed.value = false
}

const captions = computed(() => !local.value && width.value >= 900)
const radius = computed(() => (captions.value ? Math.min(36, Math.round(width.value / 36)) : 25))
const points = computed(() => {
  const w = width.value
  const h = height.value
  const count = nodes.value.length
  return nodes.value.map((s, i) => {
    const angle = ((i - 1) * 2 * Math.PI) / Math.max(count - 1, 1)
    if (local.value) {
      return {
        s,
        x: 320 + (i ? 225 * Math.cos(angle - 0.65) : 0),
        y: 125 + (i ? 78 * Math.sin(angle - 0.65) : 0),
      }
    }
    if (count === 2) {
      const offset = i ? 1 : -1
      return { s, x: w * (0.5 + offset * 0.27), y: h * (0.5 + offset * 0.22) }
    }
    const inset = captions.value ? 120 : 50
    const center = h * 0.55
    if (!i) return { s, x: w / 2, y: center }
    // Keep the upper arc clear of the open details without narrowing the lower arc
    const upper = Math.sin(angle) < 0
    const span = upper && captions.value && !collapsed.value ? w - 300 : w
    const x = span / 2 + (span / 2 - inset) * Math.cos(angle)
    const y = center + (upper ? center - 60 : h - center - (captions.value ? 82 : 50)) * Math.sin(angle)
    return { s, x, y }
  })
})
const edges = computed(() =>
  points.value.flatMap((p) =>
    links(p.s).flatMap((id) => {
      const to = points.value.find((q) => q.s.id === id)
      if (!to) return []
      const dx = to.x - p.x,
        dy = to.y - p.y,
        length = Math.hypot(dx, dy)
      const bend = !local.value && length > 300 ? 80 : 0
      return [
        {
          from: p.s.id,
          to: id,
          correction: p.s.replacedBy === id,
          path:
            'M ' +
            p.x +
            ' ' +
            p.y +
            ' Q ' +
            ((p.x + to.x) / 2 - (bend * dy) / length) +
            ' ' +
            ((p.y + to.y) / 2 + (bend * dx) / length) +
            ' ' +
            (to.x - ((radius.value + 3) * dx) / length) +
            ' ' +
            (to.y - ((radius.value + 3) * dy) / length),
        },
      ]
    })
  )
)
const related = computed(() =>
  edges.value.filter((e) => e.from === current.value.id || e.to === current.value.id)
)
const marker = computed(() => (local.value ? 'ref-local' : 'ref-space'))
</script>
<template>
  <div :class="local ? 'local' : 'full'">
    <div class="between">
      <h2 v-if="local" class="row"><Network />{{ t('关联研究', 'Related studies') }}</h2>
      <h1 v-else>{{ t('关系图谱', 'Research graph') }}</h1>
      <button v-if="local" class="link" @click="go('graph/' + space + '/' + current.id)">
        <Expand />{{ t('完整图谱', 'Full graph') }}
      </button>
      <select
        v-else
        :value="space"
        aria-label="Space"
        @change="go('graph/' + ($event.target as HTMLSelectElement).value)"
      >
        <option v-for="s in spaces" :value="s" :key="s">{{ tx(names[s]) }}</option>
      </select>
    </div>
    <div class="graphbody card">
      <div class="sky">
        <svg ref="canvas" :viewBox="local ? '0 0 640 250' : undefined" :aria-label="t('选择研究节点', 'Select a study')">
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
          <path
            v-for="e in edges"
            :key="e.from + '-' + e.to"
            :d="e.path"
            :stroke="e.correction ? '#ffca84' : '#bcb5ff'"
            :stroke-dasharray="e.correction ? '6 4' : ''"
            fill="none"
            :opacity="e.from === current.id || e.to === current.id ? 1 : 0.3"
            :marker-end="'url(#' + marker + ')'"
          />
          <g
            v-for="{ s, x, y } in points"
            :key="s.id"
            :transform="'translate(' + x + ' ' + y + ')'"
            role="button"
            :aria-label="'R' + s.id + ' ' + tx(s.title)"
            tabindex="0"
            @click="selectStudy(s.id)"
            @keydown.enter="selectStudy(s.id)"
            @keydown.space.prevent="selectStudy(s.id)"
          >
            <title>{{ tx(s.title) }}</title>
            <circle :r="radius + 8" fill="#b4a1ff" :opacity="s.id === current.id ? 0.34 : 0.08" />
            <circle
              :r="radius"
              :fill="s.id === current.id ? '#7965dc' : '#30305b'"
              :stroke="s.id === current.id ? 'white' : '#968ad3'"
            />
            <text fill="white" text-anchor="middle" y="5" :font-size="Math.round(radius * 0.6)">R{{ s.id }}</text>
            <foreignObject v-if="captions" x="-110" :y="radius + 13" width="220" height="26">
              <div class="caption">{{ tx(s.title) }}</div>
            </foreignObject>
          </g>
        </svg>
        <div class="legend">
          {{ t('实线 → 引用　 虚线 ⇢ 修正为', 'Solid → cites    Dashed ⇢ superseded by') }}
        </div>
      </div>
      <section :class="{ collapsed }">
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
          <h3>{{ tx(current.title) }}</h3>
          <p>{{ tx(current.summary) }}</p>
          <button class="primary" v-if="focus?.id !== current.id" @click="go('read/' + current.id)">
            {{ t('阅读研究', 'Read study') }}<ArrowRight />
          </button>
          <div v-if="related.length" class="relations">
            <button
              v-for="e in related"
              :key="e.from + '_' + e.to"
              @click="selected = e.from === current.id ? e.to : e.from"
            >
              {{
                e.correction
                  ? e.from === current.id
                    ? t('修正为', 'Superseded by')
                    : t('修正了', 'Corrects')
                  : e.from === current.id
                    ? t('引用', 'Cites')
                    : t('被引用于', 'Cited by')
              }}
              R{{ e.from === current.id ? e.to : e.from }}
            </button>
          </div>
        </template>
      </section>
    </div>
  </div>
</template>
<style scoped>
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
.sky svg {
  width: 100%;
  height: auto;
  stroke-width: 1.4;
  margin-bottom: 26px;
}
g {
  cursor: pointer;
}
g:hover circle,
g:focus circle {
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
.full .sky svg {
  position: absolute;
  inset: 0 0 32px;
  width: 100%;
  height: calc(100% - 32px);
  margin: 0;
}
.caption {
  text-align: center;
  color: #f2f0ff;
  text-shadow: 0 1px 3px #13132e, 0 0 5px #171832;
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
  .local .sky svg {
    min-width: 355px;
  }
  .legend {
    font-size: 11px;
  }
}
</style>
