import type { ReactNode } from 'react'

// A preview of formatted text: a small part of Markdown (headings, paragraphs, bold and italic, links, lists,
// code, quotes) turned into React elements. It never inserts HTML: whatever else is in the text, raw HTML
// included, shows as text. Links go only to http, https and mailto addresses; any other link shows as its text.

const SAFE_LINK = /^(https?:\/\/|mailto:)/i
const MAX_DEPTH = 4

type Pattern = { re: RegExp; render: (match: RegExpExecArray, key: string, depth: number) => ReactNode }

const PATTERNS: Pattern[] = [
  { re: /`([^`]+)`/, render: (m, key) => <code key={key}>{m[1]}</code> },
  { re: /\*\*([^*]+?)\*\*/, render: (m, key, depth) => <strong key={key}>{inline(m[1], depth + 1)}</strong> },
  { re: /__([^_]+?)__/, render: (m, key, depth) => <strong key={key}>{inline(m[1], depth + 1)}</strong> },
  { re: /\*([^*\s][^*]*?)\*/, render: (m, key, depth) => <em key={key}>{inline(m[1], depth + 1)}</em> },
  { re: /(?<![A-Za-z0-9])_([^_\s][^_]*?)_(?![A-Za-z0-9])/, render: (m, key, depth) => <em key={key}>{inline(m[1], depth + 1)}</em> },
  {
    re: /\[([^\]]+)\]\(([^)\s]+)\)/,
    render: (m, key, depth) =>
      SAFE_LINK.test(m[2]) ? (
        <a key={key} href={m[2]} target="_blank" rel="noreferrer noopener">
          {inline(m[1], depth + 1)}
        </a>
      ) : (
        <span key={key}>{m[0]}</span>
      ),
  },
]

// The inline parts of one paragraph or heading.
export function inline(text: string, depth = 0): ReactNode[] {
  if (depth > MAX_DEPTH) return [text]
  const out: ReactNode[] = []
  let rest = text
  let n = 0
  while (rest) {
    let best: { pattern: Pattern; match: RegExpExecArray } | null = null
    for (const pattern of PATTERNS) {
      const match = pattern.re.exec(rest)
      if (match && (!best || match.index < best.match.index)) best = { pattern, match }
    }
    if (!best) {
      out.push(rest)
      break
    }
    if (best.match.index > 0) out.push(rest.slice(0, best.match.index))
    out.push(best.pattern.render(best.match, `i${depth}-${n++}`, depth))
    rest = rest.slice(best.match.index + best.match[0].length)
  }
  return out
}

type Block =
  | { kind: 'heading'; level: number; text: string }
  | { kind: 'paragraph'; text: string }
  | { kind: 'code'; text: string }
  | { kind: 'quote'; lines: string[] }
  | { kind: 'list'; ordered: boolean; items: string[] }

const HEADING = /^(#{1,6})\s+(.*)$/
const BULLET = /^\s*[-*+]\s+(.*)$/
const NUMBERED = /^\s*\d{1,9}[.)]\s+(.*)$/

// The blocks of a text, line by line.
export function blocks(text: string): Block[] {
  const lines = text.replace(/\r\n/g, '\n').split('\n')
  const out: Block[] = []
  let paragraph: string[] = []
  const flush = () => {
    if (paragraph.length > 0) out.push({ kind: 'paragraph', text: paragraph.join(' ') })
    paragraph = []
  }
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    if (line.trim() === '') {
      flush()
      continue
    }
    if (line.trimStart().startsWith('```')) {
      flush()
      const code: string[] = []
      i++
      while (i < lines.length && !lines[i].trimStart().startsWith('```')) code.push(lines[i++])
      out.push({ kind: 'code', text: code.join('\n') })
      continue
    }
    const heading = HEADING.exec(line)
    if (heading) {
      flush()
      out.push({ kind: 'heading', level: heading[1].length, text: heading[2] })
      continue
    }
    if (line.trimStart().startsWith('>')) {
      flush()
      const quote: string[] = []
      while (i < lines.length && lines[i].trimStart().startsWith('>')) quote.push(lines[i++].trimStart().replace(/^>\s?/, ''))
      i--
      out.push({ kind: 'quote', lines: quote })
      continue
    }
    const bullet = BULLET.exec(line)
    const numbered = NUMBERED.exec(line)
    if (bullet || numbered) {
      flush()
      const ordered = !bullet
      const items: string[] = []
      while (i < lines.length) {
        const item = (ordered ? NUMBERED : BULLET).exec(lines[i])
        if (!item) break
        items.push(item[1])
        i++
      }
      i--
      out.push({ kind: 'list', ordered, items })
      continue
    }
    paragraph.push(line.trim())
  }
  flush()
  return out
}
