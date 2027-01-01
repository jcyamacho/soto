<script setup lang="ts">
import { computed } from 'vue'
import type { Tree } from './demo'
import TreeSymbol from './TreeSymbol.vue'

const props = defineProps<{ trees: Tree[] }>()

const width = 700
const height = 600

const hasGroup = computed(() => props.trees.some((tree) => tree.id.startsWith('promo-')))

function place(x: number, y: number) {
  return { left: `${(x / width) * 100}%`, top: `${(y / height) * 100}%` }
}
</script>

<template>
  <div class="plan">
    <svg :viewBox="`0 0 ${width} ${height}`" aria-hidden="true">
      <g class="beds">
        <path
          d="M 30 92 C 34 34 92 26 138 32 C 196 38 222 74 218 146 C 212 276 224 400 214 492 C 206 570 148 580 98 574 C 40 566 20 532 24 460 C 30 330 18 204 30 92 Z"
        />
        <path
          d="M 276 84 C 288 32 356 40 440 38 C 536 34 636 22 668 74 C 690 118 688 216 658 260 C 620 296 530 280 450 286 C 372 292 296 294 276 244 C 260 194 266 132 276 84 Z"
        />
        <path
          d="M 274 376 C 286 326 372 338 462 334 C 552 330 642 322 668 372 C 688 424 686 504 658 544 C 620 582 530 568 450 572 C 372 576 296 578 276 532 C 260 488 262 428 274 376 Z"
        />
      </g>

      <Transition name="hedge">
        <rect v-if="hasGroup" class="hedge" x="298" y="362" width="348" height="160" rx="80" />
      </Transition>

      <TransitionGroup name="grow">
        <g v-for="tree in trees" :key="tree.id" :transform="`translate(${tree.x} ${tree.y})`">
          <g class="growth">
            <TreeSymbol
              :species="tree.species"
              :seed="tree.id"
              :radius="tree.radius"
              :state="tree.state"
            />
          </g>
        </g>
      </TransitionGroup>
    </svg>

    <p class="bed-name" :style="place(121, 32)">~/code</p>
    <p class="bed-name" :style="place(470, 36)">~/soto/api</p>
    <p class="bed-name" :style="place(470, 333)">~/soto/checkout</p>

    <TransitionGroup name="label">
      <p
        v-for="tree in trees"
        :key="tree.id"
        class="tree-name"
        :style="place(tree.x, tree.y + tree.radius + 14)"
      >
        {{ tree.label
        }}<span
          v-if="tree.state === 'merged' || tree.state === 'dirty'"
          class="state"
          :class="tree.state"
          >{{ tree.state }}</span
        >
      </p>
      <p v-if="hasGroup" key="group" class="tree-name group-name" :style="place(472, 543)">
        checkout-promo-codes
      </p>
    </TransitionGroup>
  </div>
</template>

<style scoped>
.plan {
  position: relative;
  aspect-ratio: 700 / 600;
  font-variation-settings: 'MONO' 1;
}

svg {
  display: block;
  inline-size: 100%;
  block-size: 100%;
  overflow: visible;
}

.beds path {
  fill: #194130;
  stroke: #e9e2c4;
  stroke-opacity: 0.38;
  stroke-width: 1.5;
}

.hedge {
  fill: #235440;
  stroke: #e9e2c4;
  stroke-width: 7;
  stroke-linecap: round;
  stroke-dasharray: 0.1 11.5;
}

.plan p {
  position: absolute;
  translate: -50% -50%;
  margin: 0;
  text-align: center;
  white-space: nowrap;
  font-size: 0.8125rem;
  line-height: 1.35;
}

.plan .bed-name {
  padding-inline: 0.6em;
  background: #1d4a37;
  color: #c3d2bd;
}

.plan .tree-name {
  translate: -50% 0;
  color: #fffbe8;
  font-weight: 550;
}
.plan .group-name {
  translate: -50% -50%;
}

.state {
  display: block;
}
.state.merged {
  color: #f4c470;
}
.state.dirty {
  color: #ff9dbd;
}

.hedge-enter-active,
.hedge-leave-active,
.label-enter-active,
.label-leave-active {
  transition: opacity 0.4s;
}
.label-enter-active {
  transition-delay: 0.35s;
}
.hedge-enter-from,
.hedge-leave-to,
.label-enter-from,
.label-leave-to {
  opacity: 0;
}

.grow-enter-active,
.grow-leave-active {
  transition: opacity 0.3s;
}
.grow-enter-from,
.grow-leave-to {
  opacity: 0;
}

@media (prefers-reduced-motion: no-preference) {
  .grow-enter-active {
    transition-duration: 0.9s;
  }
  .grow-leave-active {
    transition-duration: 0.5s;
  }
  .grow-enter-from,
  .grow-leave-to {
    opacity: 1;
  }

  .grow-enter-active .growth {
    transition:
      scale 0.9s cubic-bezier(0.2, 1.3, 0.4, 1),
      rotate 0.9s cubic-bezier(0.2, 0.8, 0.3, 1);
  }
  .grow-leave-active .growth {
    transition:
      scale 0.5s cubic-bezier(0.6, 0, 0.9, 0.4),
      rotate 0.5s ease-in;
  }
  .grow-enter-from .growth {
    scale: 0;
    rotate: -50deg;
  }
  .grow-leave-to .growth {
    scale: 0;
    rotate: 25deg;
  }
}

@media (max-width: 480px) {
  .plan p {
    font-size: 0.6875rem;
  }
}
</style>
