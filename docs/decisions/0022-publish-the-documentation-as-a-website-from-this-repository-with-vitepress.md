---
status: accepted
date: 2027-01-01
---

# Publish the documentation as a website from this repository with VitePress

## Context and Problem Statement

The documentation of soto consists of Markdown files in the repository. People
and coding agents read these files directly, and links connect them. A new user
also needs a website that shows what soto does, can be searched, and describes
the version that the package managers install. A website with its own copy of the
text becomes wrong when a change reaches only one of the two copies. Where does
the website live, what generates it, and when is it published?

## Decision Drivers

* Each text exists once, and a change to the behavior and its documentation
  reaches the website without more work.
* The Markdown files stay readable and linked on GitHub and in an editor.
* The website describes the released version of soto.
* Publishing needs no server and no secret.
* The start page can have its own design.

## Considered Options

* VitePress in this repository, published to GitHub Pages
* Starlight in this repository, published to GitHub Pages
* A website in its own repository
* No website, only the Markdown files on GitHub

## Decision Outcome

Chosen option: "VitePress in this repository, published to GitHub Pages",
because it generates the pages from the existing Markdown files without a copy
and without metadata in each file.

* **Content:** the website has its own directory for the start page, the theme,
  and the configuration. Every other page comes from a Markdown file that the
  repository already has.
* **Links:** the Markdown files keep links that work on GitHub. The website
  changes each link to the page of that file, or to the file on GitHub when it
  has no page. A link to a file that does not exist fails the build.
* **Publication:** a release tag publishes the website. A maintainer can also
  publish it by hand.
* **Checks:** every pull request builds the website. The checks of the Go code
  do not need the tools of the website.

### Consequences

* Good, because one change can contain the code, its documentation, and the
  website.
* Good, because a broken link in the documentation fails a check.
* Bad, because the repository gets a second toolchain, Bun, with dependencies
  that need updates.
* Bad, because a correction to the text is not on the website until the next
  release, unless a maintainer publishes it by hand.
* Bad, because the latest stable version of VitePress is from August 2025, and
  version 2 is still an alpha. An upgrade can need changes to the theme.
* Bad, because that version depends on a version of Vite with known
  vulnerabilities in its development server. The website must replace it with a
  newer one that VitePress does not officially support.

### Confirmation

The build of the website in each pull request will fail on a broken link. After
a release, a maintainer will check that the website describes the new version.

## Pros and Cons of the Options

### VitePress in this repository, published to GitHub Pages

* Good, because it reads Markdown files from any directory and takes the title
  of a page from its first heading.
* Good, because it includes search, a dark theme, and code highlighting.
* Bad, because a custom start page needs Vue.
* Bad, because its stable version gets few releases.

### Starlight in this repository, published to GitHub Pages

* Good, because it has frequent releases.
* Good, because it includes search and a dark theme.
* Bad, because it reads the pages only from a fixed directory and requires a
  `title` field in each file. The files must move, or a script must copy and
  change them.

### A website in its own repository

* Good, because this repository keeps one toolchain.
* Bad, because a change to the behavior needs a second change in another
  repository. No check notices when it is missing.

### No website, only the Markdown files on GitHub

* Good, because there is nothing to build or publish.
* Bad, because a reader cannot search only the documentation.
* Bad, because GitHub shows the files of the main branch, which can describe
  behavior that is not released.

## More Information

* [VitePress: source directory](https://vitepress.dev/guide/routing#source-directory)
* [Starlight: the `title` field](https://starlight.astro.build/reference/frontmatter/#title-required)

Consider this decision again if VitePress stops working with a version of Vite
that gets security fixes.
