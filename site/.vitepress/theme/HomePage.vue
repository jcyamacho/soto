<script setup lang="ts">
import { withBase } from 'vitepress'
import CopyCommand from './CopyCommand.vue'
import GroveDemo from './GroveDemo.vue'
import TreeSymbol, { type TreeState } from './TreeSymbol.vue'

const byHand = `git -C ~/code/api fetch origin
git -C ~/code/api worktree add --no-track \\
    -b promo-codes ~/work/api-promo origin/main
ln -s ~/code/api/.env ~/work/api-promo/.env
(cd ~/work/api-promo && npm ci)

git -C ~/code/web fetch origin
git -C ~/code/web worktree add \\
    ~/work/web-promo promo-codes
ln -s ~/code/web/.env ~/work/web-promo/.env
(cd ~/work/web-promo && npm ci)`

const setupScript = `#!/bin/sh
ln -sf "$SOTO_SOURCE/.env" .env
npm ci`

const teardownScript = `#!/bin/sh
docker compose down --volumes`

const removals: { before: TreeState; after: TreeState; when: string; result: string }[] = [
  {
    before: 'merged',
    after: 'gone',
    when: 'Everything is merged or pushed',
    result: 'soto removes the directory and the local branch.',
  },
  {
    before: 'clean',
    after: 'stump',
    when: 'Some commits exist only here',
    result: 'soto removes the directory and keeps the branch, with every commit.',
  },
  {
    before: 'dirty',
    after: 'dirty',
    when: 'There are uncommitted changes',
    result: 'soto stops and removes nothing, unless you pass --force.',
  },
]
</script>

<template>
  <div class="home">
    <section class="hero">
      <div class="hero-grid">
        <div class="intro">
          <h1>Give every branch its own directory</h1>
          <p>
            soto turns Git worktrees into workspaces. Work on many branches at once, in one
            repository or in several, yourself or with coding agents.
          </p>
          <div class="start">
            <CopyCommand command="brew install jcyamacho/tap/soto" />
            <a class="primary" :href="withBase('/guide#install')">Get started</a>
          </div>
        </div>
        <GroveDemo />
      </div>
    </section>

    <section class="band compare">
      <div class="lead">
        <h2>One command instead of a page of them</h2>
        <p>
          <code>git worktree</code> creates the directory. Choosing a path, fetching the right base,
          linking ignored files, and repeating it all in the next repository is up to you. soto does
          that part.
        </p>
      </div>
      <figure class="by-hand">
        <figcaption>By hand, for two repositories</figcaption>
        <pre tabindex="0"><code>{{ byHand }}</code></pre>
      </figure>
      <figure class="with-soto">
        <figcaption>With soto, once the repositories have setup scripts</figcaption>
        <pre tabindex="0"><code>soto create -p checkout promo-codes</code></pre>
      </figure>
    </section>

    <section class="band removal">
      <div class="lead">
        <h2>Clean up without losing work</h2>
        <p>
          <code>soto remove</code> checks every repository before it changes anything. What happens
          to the directory and the branch depends on what you would lose. Files that Git ignores go
          with the directory.
        </p>
      </div>
      <ul>
        <li v-for="removal in removals" :key="removal.when">
          <svg viewBox="0 0 300 130" aria-hidden="true">
            <g transform="translate(66 65)">
              <TreeSymbol species="broadleaf" seed="removal" :radius="50" :state="removal.before" />
            </g>
            <path class="becomes" d="M138 65h24m-8-8 8 8-8 8" />
            <g transform="translate(234 65)">
              <TreeSymbol species="broadleaf" seed="removal" :radius="50" :state="removal.after" />
            </g>
          </svg>
          <h3>{{ removal.when }}</h3>
          <p>{{ removal.result }}</p>
        </li>
      </ul>
      <p class="more">
        <a :href="withBase('/commands#safety-rules')">Read all the safety rules</a>
      </p>
    </section>

    <section class="band scripts">
      <div class="lead">
        <h2>Ready to run when you arrive</h2>
        <p>
          A new worktree has no <code>.env</code> and no dependencies. Write a setup script once,
          and soto runs it in every new workspace. A teardown script stops what the setup started.
        </p>
        <p>
          Both live in your own configuration. soto never runs a script that comes from a
          repository.
        </p>
        <p class="more"><a :href="withBase('/scripts')">Write a setup script</a></p>
      </div>
      <div class="files">
        <figure>
          <figcaption>setup</figcaption>
          <pre tabindex="0"><code>{{ setupScript }}</code></pre>
        </figure>
        <figure>
          <figcaption>teardown</figcaption>
          <pre tabindex="0"><code>{{ teardownScript }}</code></pre>
        </figure>
      </div>
    </section>

    <section class="band agents">
      <div class="lead">
        <h2>Agents use the same commands as you</h2>
        <p>
          Give each coding agent its own workspace, so that they do not edit the same files. soto
          never asks for confirmation, and its output is easy to read from a program.
        </p>
        <p class="more">
          <a :href="withBase('/llms.txt')" target="_self">Give your agent llms.txt</a>
        </p>
      </div>
      <div class="streams">
        <pre tabindex="0"><code>cd "$(soto create fix-login)"</code></pre>
        <dl>
          <div>
            <dt>Standard output</dt>
            <dd>
              <code class="result">/home/me/soto/api/api-fix-login</code>Only the result, so a
              script can use it.
            </dd>
          </div>
          <div>
            <dt>Standard error</dt>
            <dd>
              <code>api created fix-login from origin/main</code>The report for each repository.
            </dd>
          </div>
          <div>
            <dt>Exit code</dt>
            <dd><code>0</code>Or 1 when something failed, and 2 when the command line is wrong.</dd>
          </div>
        </dl>
      </div>
    </section>

    <footer>
      <p>“Soto” is the Spanish word for a small group of trees.</p>
      <nav aria-label="Footer">
        <a :href="withBase('/guide')">Guide</a>
        <a :href="withBase('/commands')">Commands</a>
        <a href="https://github.com/jcyamacho/soto">GitHub</a>
      </nav>
    </footer>
  </div>
</template>

<style scoped>
.home {
  --gutter: clamp(1.25rem, 4vw, 3rem);
  --measure: 78rem;
  overflow-x: clip;
}

h1,
h2,
h3,
p,
figure,
pre,
ul,
dl,
dd {
  margin: 0;
}
ul {
  padding: 0;
  list-style: none;
}

h1,
h2 {
  font-family: var(--font-display);
  text-wrap: balance;
}

.hero {
  color-scheme: dark;
  background: #1d4a37;
  color: #fffbe8;
}

.hero-grid {
  display: grid;
  grid-template:
    'intro' auto
    'grove' auto
    'terminal' auto
    'note' auto / minmax(0, 1fr);
  gap: 1.75rem;
  max-inline-size: var(--measure);
  margin-inline: auto;
  padding: clamp(2rem, 5vw, 3.5rem) var(--gutter) 2.5rem;
}

h1 {
  font-size: clamp(2.5rem, 1.6rem + 3.6vw, 4.25rem);
  line-height: 1.02;
  letter-spacing: -0.025em;
  font-weight: 800;
}
.intro > p {
  margin-block: 1.25rem 1.75rem;
  max-inline-size: 34rem;
  color: #d5dfcd;
  font-size: 1.125rem;
  line-height: 1.55;
}

.start {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.9rem;
}

.primary {
  display: inline-flex;
  align-items: center;
  min-block-size: 2.95rem;
  padding-inline: 1.3rem;
  border-radius: 8px;
  background: #fffbe8;
  color: #143627;
  font-weight: 700;
  transition: background-color 0.15s;
}

.primary:hover {
  background: #ffffff;
}
.home a:focus-visible {
  outline: 2px solid #ff5a92;
  outline-offset: 3px;
}

@media (min-width: 62rem) {
  .hero-grid {
    grid-template:
      'intro grove' auto
      'terminal grove' auto
      'terminal note' 1fr / minmax(0, 1fr) minmax(0, 1.22fr);
    column-gap: 3rem;
    row-gap: 1.25rem;
  }
}

.band {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 2.25rem clamp(2rem, 5vw, 4.5rem);
  max-inline-size: var(--measure);
  margin-inline: auto;
  padding: clamp(3.5rem, 8vw, 6.5rem) var(--gutter) 0;
}

h2 {
  font-size: clamp(1.75rem, 1.35rem + 1.6vw, 2.5rem);
  line-height: 1.12;
  letter-spacing: -0.015em;
  font-weight: 750;
}
.lead p {
  margin-block-start: 1rem;
  max-inline-size: 36rem;
  color: var(--vp-c-text-2);
  font-size: 1.0625rem;
  line-height: 1.6;
}
.lead p code {
  color: var(--vp-c-text-1);
  font-size: 0.94em;
}

.more a {
  color: var(--vp-c-brand-1);
  font-weight: 650;
  text-decoration: underline;
  text-decoration-thickness: 1.5px;
  text-underline-offset: 4px;
}
.more a:hover {
  text-decoration-thickness: 3px;
}

figcaption {
  margin-block-end: 0.5rem;
  color: var(--vp-c-text-2);
  font-size: 0.9375rem;
  font-weight: 600;
}

pre {
  padding: 1.1rem 1.25rem;
  overflow-x: auto;
  border-radius: 8px;
  background: var(--vp-code-block-bg);
  font-size: 0.875rem;
  line-height: 1.7;
}
pre:focus-visible {
  outline: 2px solid var(--vp-c-brand-1);
  outline-offset: 2px;
}

.by-hand code {
  color: var(--vp-c-text-2);
}
.with-soto pre {
  background: #1d4a37;
  color: #fffbe8;
  font-size: clamp(0.875rem, 0.6rem + 1.1vw, 1.1875rem);
  font-weight: 650;
}

.removal ul {
  display: grid;
  gap: 2.5rem clamp(1.5rem, 3vw, 2.5rem);
}
.removal svg {
  display: block;
  inline-size: 100%;
  margin-block-end: 1.1rem;
  border-radius: 8px;
  background: #1d4a37;
}
.becomes {
  fill: none;
  stroke: #e9e2c4;
  stroke-width: 2;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.removal h3 {
  font-size: 1.125rem;
  line-height: 1.35;
  font-weight: 700;
}
.removal li p {
  margin-block-start: 0.35rem;
  color: var(--vp-c-text-2);
  line-height: 1.55;
}

.files {
  display: grid;
  align-content: start;
  gap: 1.5rem;
}
.files figcaption {
  font-variation-settings: 'MONO' 1;
}

.streams {
  min-inline-size: 0;
}
.streams > pre {
  font-weight: 650;
}
.streams dl {
  margin-block-start: 1.5rem;
}
.streams dl > div {
  display: grid;
  gap: 0.25rem 1.5rem;
  padding-block: 0.9rem;
}
.streams dl > div + div {
  border-block-start: 1px solid var(--vp-c-divider);
}
.streams dt {
  font-weight: 700;
}
.streams dd {
  color: var(--vp-c-text-2);
  font-size: 0.9375rem;
  line-height: 1.55;
}
.streams dd code {
  display: block;
  color: var(--vp-c-text-1);
  font-size: 0.875rem;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

@media (min-width: 48rem) {
  .removal ul {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  .streams dl > div {
    grid-template-columns: 9rem minmax(0, 1fr);
  }
}

@media (min-width: 62rem) {
  .compare {
    grid-template: 'lead by-hand' auto 'with by-hand' 1fr / minmax(0, 1fr) minmax(0, 1fr);
  }
  .compare .lead {
    grid-area: lead;
  }
  .by-hand {
    grid-area: by-hand;
  }
  .with-soto {
    grid-area: with;
    align-self: end;
  }

  .scripts {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  }
  .agents {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  }
}

footer {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 1rem 2rem;
  max-inline-size: var(--measure);
  margin: clamp(4rem, 9vw, 7rem) auto 0;
  padding: 1.75rem var(--gutter) 2.5rem;
  color: var(--vp-c-text-2);
}

footer nav {
  display: flex;
  gap: 1.5rem;
}
footer a {
  font-weight: 600;
}
footer a:hover {
  color: var(--vp-c-brand-1);
}
</style>
