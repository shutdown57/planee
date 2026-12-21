import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import { resolve, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import { helpAssets, helpTopics, isHelpTopic } from '../app/help/catalog.ts'
import { helpCommands } from '../help/commands.ts'
import { helpDocument, helpDownloads } from '../help/package.mjs'
import en from '../help/en.ts'
import fa from '../help/fa.ts'

const root = fileURLToPath(new URL('../../', import.meta.url))
const read = path => readFileSync(resolve(root, path), 'utf8')
const inventory = read('docs/help-coverage.md')
const pages = resolve(root, 'web/app/pages')

function targetIsValid(target) {
  if (target === '/login' || target === '/help') return
  const [, topic, section] = /^\/help\/([\w-]+)(?:#([\w-]+))?$/.exec(target) ?? []
  assert.ok(isHelpTopic(topic), 'Unknown help target ' + target)
  if (section) assert.ok(helpTopics[topic].sections.includes(section), 'Unknown help section ' + target)
}

const keys = value => Object.keys(value).sort()
const prose = (value, locale, context) => {
  assert.ok(typeof value === 'string' && value.trim(), 'Empty text at ' + context)
  assert.equal((value.match(/`/g)?.length ?? 0) % 2, 0, 'Unmatched inline code at ' + context)
  if (locale === 'fa') assert.match(value, /\p{Script=Arabic}/u, 'Persian prose missing at ' + context)
}
const commandAndAssetKeys = new Set()
for (const [locale, content] of Object.entries({ en, fa })) {
  assert.deepEqual(keys(content), keys(helpTopics))
  for (const [topic, meta] of Object.entries(helpTopics)) {
    const article = content[topic]
    assert.deepEqual(keys(article.sections), [...meta.sections].sort(), topic)
    for (const value of [article.title, article.summary]) prose(value, locale, topic)
    assert.ok(article.aliases.length && article.aliases.every(alias => alias.trim()), topic)
    for (const related of meta.related) targetIsValid('/help/' + related)
    for (const [section, body] of Object.entries(article.sections)) {
      const context = topic + '#' + section
      prose(body.title, locale, context)
      assert.ok(body.blocks.length, context)
      assert.deepEqual(body.blocks.map(block => keys(block)[0]), en[topic].sections[section].blocks.map(block => keys(block)[0]), context)
      for (const [index, block] of body.blocks.entries()) {
        if ('command' in block || 'asset' in block) {
          const field = 'command' in block ? 'command' : 'asset'
          assert.ok(Object.hasOwn(field === 'command' ? helpCommands : helpAssets, block[field]), context)
          assert.equal(block[field], en[topic].sections[section].blocks[index][field], context)
          commandAndAssetKeys.add(field + ':' + block[field])
        }
        if ('text' in block) prose(block.text, locale, context)
        if ('steps' in block || 'list' in block) {
          const field = 'steps' in block ? 'steps' : 'list'
          assert.ok(block[field].length, context)
          assert.equal(block[field].length, en[topic].sections[section].blocks[index][field].length, context)
          for (const item of block[field]) prose(item, locale, context)
        }
        if ('link' in block) {
          targetIsValid(block.link.target)
          assert.equal(block.link.target, en[topic].sections[section].blocks[index].link.target, context)
          prose(block.link.label, locale, context)
        }
        if ('table' in block) {
          const english = en[topic].sections[section].blocks[index].table
          assert.equal(block.table.rows.length, english.rows.length, context)
          assert.equal(block.table.headings.length, english.headings.length, context)
          for (const caption of block.table.headings) prose(caption, locale, context)
          for (const row of block.table.rows) {
            assert.equal(row.length, block.table.headings.length, context)
            for (const cell of row) prose(cell, cell.startsWith('`') && cell.endsWith('`') ? 'en' : locale, context)
          }
        }
      }
    }
  }
}
assert.equal(commandAndAssetKeys.size, keys(helpAssets).length + keys(helpCommands).length)
for (const target of inventory.matchAll(/\]\((\/help\/[^)]+)\)/g)) targetIsValid(target[1])
for (const page of readdirSync(pages, { recursive: true, withFileTypes: true })) {
  if (!page.isFile() || !page.name.endsWith('.vue')) continue
  const path = relative(root, resolve(page.parentPath, page.name))
  if (!path.startsWith('web/app/pages/help/')) assert.ok(inventory.includes(path), 'Missing page coverage for ' + path)
}
for (const [, path] of inventory.matchAll(/`((?:web|api|docs|skills)\/[^\s`]+)`/g)) read(path)

const tools = [...read('api/internal/agentclient/mcp.go').matchAll(/addTool\(server, "([^"]+)"/g)].map(match => '`' + match[1] + '`').sort()
assert.ok(tools.length > 0)
for (const content of [en, fa]) {
  const reference = content['agent-reference'].sections.tools.blocks[0].table
  assert.deepEqual(reference.rows.map(row => row[0]).sort(), tools, 'MCP tool coverage')
}

if (process.argv.includes('--build')) {
  const output = resolve(root, 'web/.output')
  const privateDir = resolve(output, 'private-help')
  const publicDir = resolve(output, 'public')
  assert.deepEqual(readdirSync(privateDir).sort(), ['SKILL.md', 'en.json', 'fa.json', 'openapi.json'])
  for (const [filename, source] of Object.entries(helpDownloads)) {
    assert.deepEqual(readFileSync(resolve(privateDir, filename)), readFileSync(source), filename)
  }
  for (const [locale, articles] of Object.entries({ en, fa })) {
    assert.deepEqual(JSON.parse(readFileSync(resolve(privateDir, locale + '.json'), 'utf8')), helpDocument(articles))
  }
  const publicFiles = readdirSync(publicDir, { recursive: true, withFileTypes: true }).filter(item => item.isFile())
  const articlePassages = [en, fa].flatMap(content => Object.values(content)
    .flatMap(article => Object.values(article.sections)
      .flatMap(section => section.blocks.flatMap(block =>
        'text' in block ? [block.text] : 'steps' in block ? block.steps : 'list' in block ? block.list : []))))
  const privatePassages = [...articlePassages.filter(passage => passage.length >= 30), ...Object.values(helpCommands)]
  for (const file of publicFiles) {
    const path = relative(publicDir, resolve(file.parentPath, file.name))
    assert.doesNotMatch(path, /(^|\/)(?:private-help|help|_planee)(?:\/|$)|(?:^|\/)(?:SKILL|openapi)\..*\.(?:md|json)$|(?:^|\/)(?:SKILL\.md|openapi\.json)$/i)
    if (!/\.(?:m?js|json|html)$/i.test(path)) continue
    const response = readFileSync(resolve(file.parentPath, file.name), 'utf8')
    for (const passage of privatePassages) {
      assert.ok(!response.includes(passage) && !response.includes(JSON.stringify(passage).slice(1, -1)), 'Private help text in ' + path)
    }
  }
}

console.log('Help coverage passed for ' + keys(helpTopics).length + ' bilingual articles and ' + tools.length + ' MCP tools.')
