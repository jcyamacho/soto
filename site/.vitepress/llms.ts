import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'
import type { DefaultTheme } from 'vitepress'
import { pageOf, resolveLink } from './pages'

interface Group {
  title: string
  pages: { text: string; link: string }[]
}

export function pageGroups(sidebar: DefaultTheme.SidebarItem[]): Group[] {
  return sidebar.map(({ text = '', items = [] }) => ({
    title: text,
    pages: items.flatMap((item) =>
      item.text !== undefined && item.link !== undefined
        ? [{ text: item.text, link: item.link }]
        : [],
    ),
  }))
}

/** Returns the index for language models that https://llmstxt.org describes. */
export function llmsIndex(
  title: string,
  summary: string,
  groups: Group[],
  siteUrl: string,
): string {
  const sections = groups.map(({ title, pages }) => {
    const links = pages.map(({ text, link }) => {
      const page = link.endsWith('/') ? `${link}index` : link

      return `- [${text}](${new URL(`.${page}.md`, siteUrl)})`
    })

    return `## ${title}\n\n${links.join('\n')}\n`
  })

  return [`# ${title}\n`, `> ${summary}\n`, ...sections].join('\n')
}

function withSiteLinks(markdown: string, sourceFile: string, siteUrl: string): string {
  return markdown.replace(/\]\(([^)\s]+)\)/g, (_, href: string) => {
    const address = resolveLink(href, sourceFile)

    return address.startsWith('/') ? `](${new URL(`.${address}`, siteUrl)})` : `](${address})`
  })
}

/** Publishes the Markdown of each page next to its HTML. */
export async function writeMarkdown(
  files: string[],
  sourceRoot: string,
  outDir: string,
  siteUrl: string,
): Promise<void> {
  for (const file of files) {
    const page = pageOf(file)

    if (page === undefined || page === 'index.md') {
      continue
    }

    const sourceFile = join(sourceRoot, file)
    const destination = join(outDir, page)
    const markdown = await readFile(sourceFile, 'utf8')

    await mkdir(dirname(destination), { recursive: true })
    await writeFile(destination, withSiteLinks(markdown, sourceFile, siteUrl))
  }
}

export async function writeIndex(content: string, outDir: string): Promise<void> {
  await writeFile(join(outDir, 'llms.txt'), content)
}
