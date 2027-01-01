import type { Species } from './crown'
import type { TreeState } from './TreeSymbol.vue'

export interface Tree {
  id: string
  label: string
  species: Species
  state: TreeState
  x: number
  y: number
  radius: number
}

export interface Step {
  command: string
  output: string[]
  note: string
  trees: Tree[]
}

const sources: Tree[] = [
  {
    id: 'source-api',
    label: 'api',
    species: 'broadleaf',
    state: 'source',
    x: 118,
    y: 160,
    radius: 74,
  },
  {
    id: 'source-web',
    label: 'web',
    species: 'conifer',
    state: 'source',
    x: 118,
    y: 442,
    radius: 72,
  },
]

const fixLogin: Tree = {
  id: 'fix-login',
  label: 'api-fix-login',
  species: 'broadleaf',
  state: 'clean',
  x: 370,
  y: 142,
  radius: 62,
}
const newSearch: Tree = {
  id: 'new-search',
  label: 'api-new-search',
  species: 'broadleaf',
  state: 'clean',
  x: 574,
  y: 150,
  radius: 62,
}

const promoCodes: Tree[] = [
  {
    id: 'promo-api',
    label: 'api',
    species: 'broadleaf',
    state: 'clean',
    x: 392,
    y: 427,
    radius: 47,
  },
  { id: 'promo-web', label: 'web', species: 'conifer', state: 'clean', x: 552, y: 427, radius: 47 },
]

// The output is what soto prints for these commands.
export const steps: Step[] = [
  {
    command: 'soto create fix-login',
    output: ['api  created  fix-login from origin/main', '/home/me/soto/api/api-fix-login'],
    note: 'The branch grows in its own directory. Your original one, ~/code/api, stays as it was.',
    trees: [...sources, fixLogin],
  },
  {
    command: 'soto create new-search',
    output: ['api  created  new-search from origin/main', '/home/me/soto/api/api-new-search'],
    note: 'Start something else without stashing. Both branches are open at the same time.',
    trees: [...sources, fixLogin, newSearch],
  },
  {
    command: 'soto create -p checkout promo-codes',
    output: [
      'api  created  promo-codes from origin/main',
      'web  tracked  promo-codes from origin/promo-codes',
      '/home/me/soto/checkout/checkout-promo-codes',
    ],
    note: 'checkout is a group of two repositories, so one command gives both the same branch.',
    trees: [...sources, fixLogin, newSearch, ...promoCodes],
  },
  {
    command: 'soto list',
    output: [
      'PROJECT   BRANCH       STATE   PATH',
      'api       fix-login    merged  /home/me/soto/api/api-fix-login',
      'api       new-search   dirty   /home/me/soto/api/api-new-search',
      'checkout  promo-codes  clean   /home/me/soto/checkout/checkout-promo-codes',
    ],
    note: 'Some work later: one branch is merged, and another has uncommitted changes.',
    trees: [
      ...sources,
      { ...fixLogin, state: 'merged' },
      { ...newSearch, state: 'dirty' },
      ...promoCodes,
    ],
  },
  {
    command: 'soto remove --merged',
    output: ['api  removed  fix-login, branch deleted'],
    note: 'Only the merged workspace goes. Work in progress stays where it is.',
    trees: [...sources, { ...newSearch, state: 'dirty' }, ...promoCodes],
  },
]

export const startingTrees = sources
