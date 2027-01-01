<script setup lang="ts">
import { computed } from 'vue'
import { blossoms, crown, type Species } from './crown'

export type TreeState = 'source' | 'clean' | 'dirty' | 'merged' | 'stump' | 'gone'

const props = defineProps<{
  species: Species
  seed: string
  radius: number
  state: TreeState
}>()

const shape = computed(() => crown(props.species, props.seed, props.radius))
const flowers = computed(() => blossoms(props.seed, props.radius))
const standing = computed(() => props.state !== 'stump' && props.state !== 'gone')
</script>

<template>
  <g class="tree" :class="state">
    <template v-if="standing">
      <path
        class="shadow"
        :d="shape.outline"
        :transform="`translate(${radius * 0.14} ${radius * 0.18})`"
      />
      <path class="foliage" :d="shape.outline" />
      <path class="branches" :d="shape.branches" />
      <template v-if="state === 'dirty'">
        <circle
          v-for="(flower, index) in flowers"
          :key="index"
          class="flower"
          :cx="flower.x"
          :cy="flower.y"
          :r="radius * 0.07"
        />
      </template>
      <circle class="trunk" :r="Math.max(4, radius * 0.07)" />
    </template>

    <template v-else>
      <path class="trace" :d="shape.outline" />
      <template v-if="state === 'stump'">
        <circle class="wood" :r="radius * 0.34" />
        <circle class="ring" :r="radius * 0.24" />
        <circle class="ring" :r="radius * 0.15" />
        <circle class="heart" :r="radius * 0.07" />
      </template>
    </template>
  </g>
</template>

<style scoped>
.tree {
  --foliage: #2f6b50;
  stroke-linejoin: round;
  stroke-linecap: round;
}

.source {
  --foliage: #285c45;
}
.merged {
  --foliage: #b9802b;
}

.shadow {
  fill: #0d261b;
  opacity: 0.55;
}
.foliage {
  fill: var(--foliage);
  stroke: #e9e2c4;
  stroke-width: 2;
  transition: fill 0.5s;
}
.branches {
  fill: none;
  stroke: #e9e2c4;
  stroke-width: 1.3;
  opacity: 0.62;
}
.trunk {
  fill: #e9e2c4;
}
.flower {
  fill: #ff5a92;
}
.trace {
  fill: none;
  stroke: #e9e2c4;
  stroke-width: 1.6;
  stroke-dasharray: 2 7;
  opacity: 0.6;
}
.wood {
  fill: #143627;
  stroke: #e9e2c4;
  stroke-width: 3;
}
.ring {
  fill: none;
  stroke: #e9e2c4;
  stroke-width: 1.2;
  opacity: 0.55;
}
.heart {
  fill: #ff5a92;
}
</style>
