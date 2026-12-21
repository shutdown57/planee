import { helpPath, helpTopics, type HelpBlock, type HelpContent, type HelpTopic } from './catalog'

function normalize(value: string) {
  return value.normalize('NFKC').toLowerCase()
    .replace(/[يى]/g, 'ی').replace(/ك/g, 'ک')
    .replace(/[۰-۹٠-٩]/g, digit => String(digit.charCodeAt(0) & 0xf))
    .replace(/[\p{M}\u0640]/gu, '')
    .replace(/[\u200c\u200d\s]+/gu, ' ').trim()
}

function searchable(block: HelpBlock): string {
  if ('text' in block) return block.text
  if ('prompt' in block) return block.prompt
  if ('steps' in block) return block.steps.join(' ')
  if ('list' in block) return block.list.join(' ')
  if ('table' in block) return [...block.table.headings, ...block.table.rows.flat()].join(' ')
  if ('link' in block) return block.link.label
  return ''
}

export function searchHelp(content: HelpContent, query: string) {
  const normalized = normalize(query)
  if (!normalized) return []
  const words = normalized.split(' ')
  const matches = (value: string) => {
    const spaced = normalize(value)
    return words.every(word => spaced.includes(word)) ||
      spaced.replaceAll(' ', '').includes(normalized.replaceAll(' ', ''))
  }

  return (Object.keys(helpTopics) as HelpTopic[]).flatMap(topic => {
    const article = content[topic]
    const sections = Object.entries(article.sections).map(([id, section]) => ({
      id, title: section.title,
      score: matches(section.title) ? 2 : matches(section.blocks.map(searchable).join(' ')) ? 1 : 0,
    }))
    const section = sections.sort((a, b) => b.score - a.score)[0]
    const topicScore = matches([article.title, ...article.aliases].join(' ')) ? 4 : matches(article.summary) ? 1 : 0
    const score = topicScore + (section?.score ?? 0)
    return score ? [{
      topic, score, href: helpPath(topic, section?.score ? section.id : undefined),
      title: article.title, section: section?.score ? section.title : '', summary: article.summary,
    }] : []
  }).sort((a, b) => b.score - a.score)
}
