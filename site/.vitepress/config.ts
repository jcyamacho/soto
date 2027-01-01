import { resolve } from 'node:path'
import { defineConfig, type DefaultTheme } from 'vitepress'
import { llmsIndex, pageGroups, writeIndex, writeMarkdown } from './llms'
import { decisionRecords, pageOf, repositoryUrl, resolveRepositoryLinks } from './pages'

// The workflow passes the address from the GitHub Pages settings.
const siteUrl = new URL(
  `${(process.env.SITE_URL ?? 'https://jcyamacho.github.io/soto').replace(/\/$/, '')}/`,
)
const base = siteUrl.pathname

const title = 'soto'
const description =
  'soto is a command-line tool that gives each Git branch its own directory, in one repository or in several at once.'

const sidebar: DefaultTheme.SidebarItem[] = [
  {
    text: 'Use soto',
    items: [
      { text: 'Guide', link: '/guide' },
      { text: 'Concepts', link: '/concepts' },
      { text: 'Commands', link: '/commands' },
      { text: 'Configuration', link: '/configuration' },
      { text: 'Setup and teardown scripts', link: '/scripts' },
    ],
  },
  {
    text: 'Develop soto',
    items: [
      { text: 'Product', link: '/product' },
      { text: 'Architecture', link: '/architecture' },
      { text: 'Development', link: '/development' },
      { text: 'Decisions', link: '/decisions/', collapsed: true, items: decisionRecords() },
    ],
  },
]

export default defineConfig({
  title,
  description,
  lang: 'en',
  base,
  cleanUrls: true,
  lastUpdated: true,

  srcDir: '..',
  srcExclude: ['!(README).md', '!(docs|site)/**/*', 'site/!(index).md', 'site/*/**'],
  rewrites: (file) => pageOf(file) ?? file,

  head: [
    ['link', { rel: 'icon', href: `${base}favicon.svg`, type: 'image/svg+xml' }],
    ['meta', { name: 'theme-color', content: '#1d4a37' }],
    ['meta', { property: 'og:type', content: 'website' }],
    ['meta', { property: 'og:site_name', content: title }],
  ],

  sitemap: { hostname: siteUrl.href },

  markdown: {
    config: resolveRepositoryLinks,
  },

  vite: {
    publicDir: resolve(import.meta.dirname, '../public'),
    plugins: [
      {
        // A compiled page imports Vue. The Markdown files are outside this
        // directory, so Node.js would not find the package from there.
        name: 'resolve-vue-from-site',
        enforce: 'pre',
        resolveId(source, _importer, options) {
          if (source === 'vue' || source.startsWith('vue/')) {
            return this.resolve(source, import.meta.filename, { ...options, skipSelf: true })
          }
        },
      },
    ],
  },

  themeConfig: {
    logo: '/favicon.svg',
    nav: [
      { text: 'Guide', link: '/guide' },
      { text: 'Commands', link: '/commands' },
      { text: 'Configuration', link: '/configuration' },
      { text: 'Releases', link: `${repositoryUrl}/releases` },
    ],
    sidebar,
    outline: { level: [2, 3] },
    search: { provider: 'local' },
    socialLinks: [{ icon: 'github', link: repositoryUrl }],
    editLink: { pattern: `${repositoryUrl}/edit/main/:path`, text: 'Edit this page on GitHub' },
  },

  transformPageData(page) {
    if (page.relativePath === 'guide.md') {
      return { title: 'Guide' }
    }
  },

  transformHead({ pageData, assets }) {
    const font = assets.find((file) => /recursive-latin-mono.*\.woff2$/.test(file))
    const pageTitle =
      pageData.frontmatter.layout === 'page' ? title : `${pageData.title} | ${title}`

    return [
      ['meta', { property: 'og:title', content: pageTitle }],
      ['meta', { property: 'og:description', content: pageData.description || description }],
      ...(font === undefined
        ? []
        : [
            [
              'link',
              { rel: 'preload', href: font, as: 'font', type: 'font/woff2', crossorigin: '' },
            ] as [string, Record<string, string>],
          ]),
    ]
  },

  async buildEnd({ pages, srcDir, outDir }) {
    await writeMarkdown(pages, srcDir, outDir, siteUrl.href)
    await writeIndex(llmsIndex(title, description, pageGroups(sidebar), siteUrl.href), outDir)
  },
})
