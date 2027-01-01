<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'

const props = defineProps<{ command: string }>()

const message = ref('')
let clearing: ReturnType<typeof setTimeout> | undefined

async function copy() {
  clearTimeout(clearing)
  message.value = ''

  try {
    await navigator.clipboard.writeText(props.command)
    message.value = 'Copied'
  } catch {
    message.value = 'Copy failed'
  }

  clearing = setTimeout(() => (message.value = ''), 2000)
}

onBeforeUnmount(() => clearTimeout(clearing))
</script>

<template>
  <div class="copy-command">
    <code>{{ command }}</code>
    <button type="button" :aria-label="`Copy ${command}`" @click="copy">
      <svg viewBox="0 0 20 20" aria-hidden="true">
        <path v-if="message === 'Copied'" d="M4 10.5l4 4 8-9" />
        <path v-else d="M7 7V3.5h9.5V13H13M3.5 7H13v9.5H3.5z" />
      </svg>
    </button>
    <span class="message" role="status">{{ message }}</span>
  </div>
</template>

<style scoped>
.copy-command {
  position: relative;
  display: inline-flex;
  align-items: center;
  max-inline-size: 100%;
  border: 1.5px solid #5f8a73;
  border-radius: 8px;
  color: #fffbe8;
}

code {
  padding: 0.6rem 0.2rem 0.6rem 0.9rem;
  font-size: 0.875rem;
  overflow-wrap: anywhere;
}

button {
  display: grid;
  place-items: center;
  min-inline-size: 2.75rem;
  min-block-size: 2.75rem;
  border-radius: 8px;
}
button:focus-visible {
  outline: 2px solid #ff5a92;
  outline-offset: 2px;
}
svg {
  inline-size: 1.15rem;
  fill: none;
  stroke: currentColor;
  stroke-width: 1.6;
  stroke-linejoin: round;
  stroke-linecap: round;
}

.message {
  position: absolute;
  inset-block-end: calc(100% + 0.35rem);
  inset-inline-end: 0;
  padding: 0.15rem 0.6rem;
  border-radius: 5px;
  background: #fffbe8;
  color: #143627;
  font-size: 0.8125rem;
  font-weight: 600;
}

.message:empty {
  opacity: 0;
}
</style>
