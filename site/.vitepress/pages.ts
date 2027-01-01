import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { dirname, relative, resolve } from 'node:path'
import type { MarkdownRenderer } from 'vitepress'

export const repositoryRoot = resolve(import.meta.dirname, '../..')
export const repositoryUrl = 'https://github.com/jcyamacho/soto'

const renamedPages: Record<string, string> = {
  'site/index.md': 'index.md',
  'README.md': 'guide.md',
  'docs/README.md': 'documents.md',
  'docs/decisions/README.md': 'decisions/index.md',
}

/** Returns the page of a Markdown file. Both paths are relative to their roots. */
export function pageOf(file: string): string | undefined {
  if (file in renamedPages) {
    return renamedPages[file]
  }

  return file.startsWith('docs/') && file.endsWith('.md') ? file.slice('docs/'.length) : undefined
}

/**
 * Returns the address on the website for a link that works on GitHub. A link to
 * a file without a page goes to that file on GitHub.
 */
export function resolveLink(href: string, sourceFile: string): string {
  if (/^([a-z][a-z+.-]*:|\/\/|#|\/)/i.test(href)) {
    return href
  }

  const [path, hash] = href.split('#', 2)
  const target = resolve(dirname(sourceFile), decodeURI(path))
  const file = relative(repositoryRoot, target)

  if (file.startsWith('..') || !existsSync(target)) {
    throw new Error(
      `${relative(repositoryRoot, sourceFile)} links to ${href}, which does not exist`,
    )
  }

  const page = pageOf(file)
  const address = page === undefined ? `${repositoryUrl}/blob/main/${file}` : `/${page}`

  return hash === undefined ? address : `${address}#${hash}`
}

export function resolveRepositoryLinks(md: MarkdownRenderer): void {
  md.core.ruler.push('repository-links', (state) => {
    const sourceFile: string = state.env.realPath ?? state.env.path

    for (const token of state.tokens.flatMap((block) => block.children ?? [])) {
      const href = token.type === 'link_open' ? token.attrGet('href') : null

      if (href !== null) {
        token.attrSet('href', resolveLink(href, sourceFile))
      }
    }
  })
}

export function decisionRecords(): { text: string; link: string }[] {
  const directory = resolve(repositoryRoot, 'docs/decisions')

  return readdirSync(directory)
    .filter((name) => /^\d{4}-.*\.md$/.test(name))
    .sort()
    .map((name) => {
      const heading = readFileSync(resolve(directory, name), 'utf8').match(/^# (.+)$/m)

      if (heading === null) {
        throw new Error(`docs/decisions/${name} has no heading`)
      }

      return {
        text: `${Number(name.slice(0, 4))}. ${heading[1].replaceAll('`', '')}`,
        link: `/decisions/${name.slice(0, -'.md'.length)}`,
      }
    })
}
