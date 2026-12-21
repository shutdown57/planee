import { copyFileSync, mkdirSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import en from './en.ts'
import fa from './fa.ts'
import { helpCommands } from './commands.ts'

const outputs = new URL('../.output/private-help/', import.meta.url)
export const helpDownloads = {
  'SKILL.md': new URL('../../skills/planee/SKILL.md', import.meta.url),
  'openapi.json': new URL('../../api/openapi.json', import.meta.url),
}

export function helpDocument(articles) {
  return { articles, commands: helpCommands }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  mkdirSync(outputs, { recursive: true })
  for (const [locale, articles] of Object.entries({ en, fa })) {
    writeFileSync(new URL(locale + '.json', outputs), JSON.stringify(helpDocument(articles)))
  }
  for (const [filename, source] of Object.entries(helpDownloads)) {
    copyFileSync(source, new URL(filename, outputs))
  }
}
