<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useTemplateRef } from 'vue'
import { startingTrees, steps } from './demo'
import GrovePlan from './GrovePlan.vue'

const done = ref(0)
const screen = useTemplateRef('screen')

const history = computed(() => steps.slice(0, done.value))
const next = computed(() => steps[done.value])
const trees = computed(() => history.value.at(-1)?.trees ?? startingTrees)
const note = computed(
  () => history.value.at(-1)?.note ?? 'Two repositories, each with one branch checked out.',
)

let firstStep: ReturnType<typeof setTimeout> | undefined

async function advance() {
  clearTimeout(firstStep)
  done.value = next.value === undefined ? 0 : done.value + 1

  await nextTick()
  screen.value?.scrollTo({ top: screen.value.scrollHeight })
}

onMounted(() => {
  firstStep = setTimeout(advance, 900)
})

onBeforeUnmount(() => clearTimeout(firstStep))
</script>

<template>
  <div class="demo">
    <GrovePlan class="grove" :trees="trees" />

    <div class="terminal">
      <div ref="screen" class="screen" role="log" aria-label="Terminal" tabindex="0">
        <div v-for="step in history" :key="step.command" class="step">
          <p class="command"><span class="prompt">$ </span>{{ step.command }}</p>
          <p v-for="line in step.output" :key="line">{{ line }}</p>
        </div>
      </div>

      <button type="button" class="next" @click="advance">
        <span v-if="next" class="command"><span class="prompt">$ </span>{{ next.command }}</span>
        <span v-else class="command">That is the whole cycle.</span>
        <span class="action">{{ next ? 'Run' : 'Start again' }}</span>
      </button>
    </div>

    <p class="note" aria-live="polite">{{ note }}</p>
  </div>
</template>

<style scoped>
.demo {
  display: contents;
}

.grove {
  grid-area: grove;
}

.terminal {
  grid-area: terminal;
  align-self: end;
  min-inline-size: 0;
  overflow: hidden;
  border-radius: 10px;
  background: #0c2018;
  color: #b9c9b8;
  font-size: 0.8125rem;
  line-height: 1.65;
  font-variation-settings: 'MONO' 1;
}

.screen {
  block-size: 11.25rem;
  padding: 0.9rem 1.1rem;
  overflow: auto;
  white-space: pre;
  scrollbar-color: #3c6752 transparent;
  scrollbar-width: thin;
}

.screen:focus-visible {
  outline: 2px solid #ff5a92;
  outline-offset: -3px;
  border-radius: 10px 10px 0 0;
}

.screen p {
  margin: 0;
  line-height: inherit;
}
.step + .step {
  margin-block-start: 0.6rem;
}
.command {
  color: #fffbe8;
  font-weight: 600;
}
.prompt {
  color: #ff8db3;
}

.next {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  inline-size: 100%;
  min-block-size: 3.25rem;
  padding: 0.5rem 0.6rem 0.5rem 1.1rem;
  background: #17382a;
  text-align: start;
  font: inherit;
  font-variation-settings: inherit;
}

.next .command {
  min-inline-size: 0;
  overflow-wrap: anywhere;
}

.action {
  flex: none;
  padding: 0.3rem 0.95rem;
  border-radius: 6px;
  background: #ff5a92;
  color: #26060f;
  font-weight: 700;
  font-variation-settings: 'MONO' 0;
  transition: background-color 0.15s;
}

.next:hover .action {
  background: #ff85ae;
}
.next:focus-visible {
  outline: 2px solid #ff5a92;
  outline-offset: -3px;
  border-radius: 0 0 10px 10px;
}

.note {
  grid-area: note;
  min-block-size: 3em;
  margin: 0;
  color: #d5dfcd;
  font-size: 0.9375rem;
  line-height: 1.5;
}
</style>
