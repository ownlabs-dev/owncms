import { blocks, inline } from './markdownParse.tsx'

// The preview. Headings start one level below the page's own (h3 and down).
export function FormattedText({ text }: { text: string }) {
  return (
    <div className="formatted-text">
      {blocks(text).map((block, index) => {
        const key = `b${index}`
        switch (block.kind) {
          case 'heading': {
            const Tag = `h${Math.min(block.level + 2, 6)}` as 'h3' | 'h4' | 'h5' | 'h6'
            return <Tag key={key}>{inline(block.text)}</Tag>
          }
          case 'code':
            return (
              <pre key={key}>
                <code>{block.text}</code>
              </pre>
            )
          case 'quote':
            return (
              <blockquote key={key}>
                {block.lines.map((line, i) => (line.trim() ? <p key={i}>{inline(line)}</p> : null))}
              </blockquote>
            )
          case 'list': {
            const List = block.ordered ? 'ol' : 'ul'
            return (
              <List key={key}>
                {block.items.map((item, i) => (
                  <li key={i}>{inline(item)}</li>
                ))}
              </List>
            )
          }
          default:
            return <p key={key}>{inline(block.text)}</p>
        }
      })}
    </div>
  )
}
