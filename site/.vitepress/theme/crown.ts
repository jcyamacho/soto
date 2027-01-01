/** A tree as a planting plan shows it: from above, with its branches. */
export interface Crown {
  outline: string
  branches: string
}

export type Species = 'broadleaf' | 'conifer'

type Random = () => number

function randomFrom(seed: string): Random {
  let state = [...seed].reduce(
    (hash, char) => Math.imul(hash ^ char.charCodeAt(0), 16777619),
    2166136261,
  )

  return () => {
    state = Math.imul(state ^ (state >>> 15), state | 1)
    state ^= state + Math.imul(state ^ (state >>> 7), state | 61)

    return ((state ^ (state >>> 14)) >>> 0) / 4294967296
  }
}

// Node.js and the browser can differ in the last digit of a sine, and the page
// that the server renders must match the one that the browser renders.
function point(angle: number, radius: number): string {
  return `${(Math.cos(angle) * radius).toFixed(1)} ${(Math.sin(angle) * radius).toFixed(1)}`
}

function broadleaf(radius: number, random: Random): Crown {
  const lobes = 11
  const step = (Math.PI * 2) / lobes
  const joints = Array.from({ length: lobes }, (_, index) => ({
    angle: index * step + (random() - 0.5) * step * 0.35,
    radius: radius * (0.84 + random() * 0.1),
  }))

  const arcs = joints.map((_, index) => {
    const next = joints[(index + 1) % lobes]
    const lobe = (radius * 0.31).toFixed(1)

    return `A ${lobe} ${lobe} 0 0 1 ${point(next.angle, next.radius)}`
  })

  const branches = joints.map((joint) => {
    const fork = joint.radius * (0.42 + random() * 0.16)
    const spread = 0.17 + random() * 0.08

    return [
      `M 0 0 L ${point(joint.angle, fork)}`,
      `L ${point(joint.angle - spread, joint.radius * 0.84)}`,
      `M ${point(joint.angle, fork)} L ${point(joint.angle + spread, joint.radius * 0.8)}`,
    ].join(' ')
  })

  return {
    outline: `M ${point(joints[0].angle, joints[0].radius)} ${arcs.join(' ')} Z`,
    branches: branches.join(' '),
  }
}

function conifer(radius: number, random: Random): Crown {
  const spikes = 17
  const step = (Math.PI * 2) / spikes
  const tips = Array.from({ length: spikes }, (_, index) => ({
    angle: index * step,
    radius: radius * (0.92 + random() * 0.14),
  }))

  const corners = tips.flatMap((tip) => [
    point(tip.angle, tip.radius),
    point(tip.angle + step / 2, radius * 0.7),
  ])

  return {
    outline: `M ${corners.join(' L ')} Z`,
    branches: tips
      .map((tip) => `M ${point(tip.angle, radius * 0.14)} L ${point(tip.angle, tip.radius * 0.86)}`)
      .join(' '),
  }
}

export function crown(species: Species, seed: string, radius: number): Crown {
  const random = randomFrom(seed)

  return species === 'broadleaf' ? broadleaf(radius, random) : conifer(radius, random)
}

/** Returns where uncommitted changes appear in a crown. */
export function blossoms(seed: string, radius: number): { x: number; y: number }[] {
  const random = randomFrom(`${seed} blossoms`)

  return Array.from({ length: 9 }, (_, index) => {
    const angle = index * 2.4 + random() * 0.5
    const distance = radius * (0.34 + random() * 0.44)

    return {
      x: Number((Math.cos(angle) * distance).toFixed(1)),
      y: Number((Math.sin(angle) * distance).toFixed(1)),
    }
  })
}
