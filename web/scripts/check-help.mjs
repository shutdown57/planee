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
const app = resolve(root, 'web/app')

function vueFiles(directory) {
  return readdirSync(directory, { recursive: true, withFileTypes: true })
    .filter(entry => entry.isFile() && entry.name.endsWith('.vue'))
    .map(entry => relative(root, resolve(entry.parentPath, entry.name)))
}

function targetIsValid(target) {
  if (['/login', '/help', '/system'].includes(target)) return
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
        if ('prompt' in block) prose(block.prompt, locale, context)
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
const workflowInventory = inventory.split('## OpenAPI operations')[0]
const workflowRows = workflowInventory.split('\n').filter(row => row.startsWith('| ') && !row.startsWith('| ---')).slice(1)
const documentedSections = new Set()
const documentedSources = new Set()
for (const row of workflowRows) {
  const [, workflow, sources, help, verification] = row.split('|').map(cell => cell.trim())
  assert.ok(workflow && sources && help && verification, 'Incomplete workflow inventory row: ' + row)
  const targets = [...help.matchAll(/\]\((\/help\/[^)]+)\)/g)].map(match => match[1])
  assert.ok(targets.length || sources.includes('web/app/pages/help/'), 'Missing workflow Help target: ' + workflow)
  for (const target of targets) {
    targetIsValid(target)
    documentedSections.add(target)
  }
  const paths = [...sources.matchAll(/`([^`]+)`/g)].map(match => match[1])
  assert.ok(paths.length, 'Missing workflow source: ' + workflow)
  for (const path of paths) documentedSources.add(path)
}
for (const path of vueFiles(pages)) {
  assert.ok(documentedSources.has(path), 'Missing page coverage for ' + path)
}
for (const [topic, meta] of Object.entries(helpTopics)) {
  for (const section of meta.sections) {
    const path = '/help/' + topic + '#' + section
    assert.ok(documentedSections.has(path), 'Missing Help workflow mapping for ' + path)
  }
}
for (const path of vueFiles(app)) {
  for (const [component] of read(path).matchAll(/<ContextHelp\b[^>]*>/g)) {
    const topic = /\stopic="([^"]+)"/.exec(component)?.[1]
    if (!topic) continue
    const section = /\ssection="([^"]+)"/.exec(component)?.[1]
    const target = '/help/' + topic + (section ? '#' + section : '')
    targetIsValid(target)
    if (section) assert.ok(documentedSections.has(target), 'Missing contextual Help coverage in ' + path)
  }
}
for (const [, path] of inventory.matchAll(/`((?:web|api|docs|skills)\/[^\s`]+)`/g)) read(path)

const operationInventory = inventory.split('## OpenAPI operations')[1].split('## Verification')[0]
const openapi = JSON.parse(read('api/openapi.json'))
const operationIDs = Object.values(openapi.paths)
  .flatMap(path => Object.values(path).map(method => method.operationId).filter(Boolean))
const documentedOperations = []
for (const row of operationInventory.split('\n').filter(row => row.startsWith('| ['))) {
  const [, help, operations] = row.split('|')
  const targets = [...help.matchAll(/\]\((\/help\/[^)]+)\)/g)].map(match => match[1])
  assert.ok(targets.length && targets.every(target => documentedSections.has(target)), 'Missing operation Help mapping: ' + row)
  for (const [, id] of operations.matchAll(/`(\w+)`/g)) documentedOperations.push(id)
}
assert.deepEqual(documentedOperations.sort(), operationIDs.sort(), 'OpenAPI operation coverage')

function validateReferences(value) {
  if (value === null || typeof value !== 'object') return
  if (typeof value.$ref === 'string' && value.$ref.startsWith('#/')) {
    const target = value.$ref.slice(2).split('/').reduce((parent, key) =>
      parent?.[key.replaceAll('~1', '/').replaceAll('~0', '~')], openapi)
    assert.ok(target !== undefined, 'Broken OpenAPI reference ' + value.$ref)
  }
  for (const child of Object.values(value)) validateReferences(child)
}
validateReferences(openapi)

const legacyRegistrations = [...read('api/internal/agentclient/mcp.go').matchAll(/add(?:Content)?Tool\(server, "([^"]+)", "([^"]+)", "(\d{3})"/g)]
const agentOperations = Object.entries(openapi.paths).filter(([path]) => path.startsWith('/agent/'))
  .flatMap(([, methods]) => Object.values(methods))
const projectRegistrations = agentOperations.filter(operation => operation['x-mcp-tool'])
  .map(operation => [undefined, operation['x-mcp-tool'], operation.operationId, operation['x-mcp-status']])
const registrations = [...legacyRegistrations, ...projectRegistrations]
const tools = registrations.map(match => '`' + match[1] + '`').sort()
assert.ok(tools.length > 0)
assert.equal(new Set(tools).size, tools.length, 'Duplicate MCP tool')
assert.deepEqual([...new Set(registrations.map(match => match[2]))].sort(),
  agentOperations.map(operation => operation.operationId).sort(), 'MCP to HTTP operation coverage')
for (const [, name, id, status] of registrations) {
  const operation = agentOperations.find(operation => operation.operationId === id)
  assert.deepEqual(operation.security, [{ AgentBearer: [] }], name + ' should use agent authentication')
  assert.ok(operation.responses[status]?.content?.['application/json']?.schema, 'Missing success schema for ' + name)
}
for (const content of [en, fa]) {
  const reference = content['agent-reference'].sections.tools.blocks[0].table
  assert.deepEqual(reference.rows.flatMap(row => row[0].match(/`[a-z_]+`/g) ?? []).sort(), tools, 'MCP tool coverage')
}

const skill = read('skills/planee/SKILL.md')
const frontmatter = /^---\r?\n([\s\S]+?)\r?\n---\r?\n/.exec(skill)?.[1] ?? ''
assert.match(frontmatter, /^name: planee$/m)
const skillDescription = /^description: (.+)$/m.exec(frontmatter)?.[1]
assert.ok(skillDescription && skillDescription.length <= 1024, 'Missing or oversized Planee skill description')
const skillCompatibility = /^compatibility: (.+)$/m.exec(frontmatter)?.[1]
assert.ok(skillCompatibility && skillCompatibility.length <= 500, 'Missing or oversized Planee skill compatibility')
const skillParameters = new Set(['`next_after`', '`request_key`', '`task_id`'])
const referencedTools = [...skill.matchAll(/`(?:whoami|[a-z]+(?:_[a-z]+)+)`/g)]
  .map(match => match[0]).filter(name => !skillParameters.has(name))
assert.deepEqual([...new Set(referencedTools)].sort(), tools, 'Downloadable skill tool coverage')
const setupTable = read('docs/agents.md').split('\n').filter(row => row.startsWith('| `'))
const setupTools = setupTable.flatMap(row => row.split('|')[1].match(/`[a-z_]+`/g) ?? [])
assert.deepEqual(setupTools.sort(), tools, 'Agent setup guide tool coverage')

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

console.log('Help coverage passed for ' + workflowRows.length + ' workflows, ' + keys(helpTopics).length +
  ' bilingual articles, ' + tools.length + ' MCP tools, and ' + operationIDs.length + ' OpenAPI operations.')
