<script setup lang="ts">
import { computed, ref } from 'vue'
import { ArrowRight, Expand, Network } from '@lucide/vue'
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
const height = computed(() => (local.value ? 250 : 470))
const points = computed(() =>
  nodes.value.map((s, i) => {
    const a = ((i - 1) * 2 * Math.PI) / Math.max(nodes.value.length - 1, 1) - 0.65
    return {
      s,
      x: 320 + (i ? 225 * Math.cos(a) : 0),
      y: height.value / 2 + (i ? (local.value ? 78 : 163) * Math.sin(a) : 0),
    }
  })
)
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
            (to.x - (28 * dx) / length) +
            ' ' +
            (to.y - (28 * dy) / length),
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
  <div :class="local ? 'local' : 'wrap'">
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
        <svg :viewBox="'0 0 640 ' + height" :aria-label="t('选择研究节点', 'Select a study')">
          <defs>
            <marker :id="marker" markerWidth="8" markerHeight="8" refX="7" refY="4" orient="auto">
              <path d="M0 0 L8 4 L0 8Z" fill="#bcb5ff" />
            </marker>
          </defs>
          <circle
            v-for="i in 130"
            :key="i"
            :cx="(i * 169.9) % 638"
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
            @click="selected = s.id"
            @keydown.enter="selected = s.id"
            @keydown.space.prevent="selected = s.id"
          >
            <title>{{ tx(s.title) }}</title>
            <circle r="33" fill="#b4a1ff" :opacity="s.id === current.id ? 0.34 : 0.08" />
            <circle
              r="25"
              :fill="s.id === current.id ? '#7965dc' : '#30305b'"
              :stroke="s.id === current.id ? 'white' : '#968ad3'"
            />
            <text fill="white" text-anchor="middle" y="5" font-size="15">R{{ s.id }}</text>
          </g>
        </svg>
        <div class="legend">
          {{ t('实线 → 引用　 虚线 ⇢ 修正为', 'Solid → cites    Dashed ⇢ superseded by') }}
        </div>
      </div>
      <section>
        <small>R{{ current.id }} · {{ tx(types[current.kind]) }} · {{ tx(states[current.status]) }}</small>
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
  display: grid;
  grid-template-columns: minmax(0, 1fr) 300px;
  overflow: hidden;
}
.sky {
  display: grid;
  align-content: center;
  position: relative;
  background: radial-gradient(ellipse at 60% 30%, #39346e, #171832 80%);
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
@media (max-width: 1140px) {
  .graphbody {
    grid-template-columns: 1fr;
  }
}
@media (max-width: 560px) {
  .sky {
    overflow-x: auto;
  }
  .sky svg {
    min-width: 395px;
  }
  .local .sky svg {
    min-width: 355px;
  }
  .legend {
    font-size: 11px;
  }
}
</style>
