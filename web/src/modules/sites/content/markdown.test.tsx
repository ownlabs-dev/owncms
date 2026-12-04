import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { FormattedText } from './markdown.tsx'
import { blocks } from './markdownParse.tsx'

const html = (text: string) => renderToStaticMarkup(<FormattedText text={text} />)

describe('formatted text preview', () => {
  it('renders headings, paragraphs, emphasis, lists, code and quotes', () => {
    const out = html('# Title\n\nSome **bold** and *italic* and `code`.\n\n- one\n- two\n\n1. first\n2. second\n\n> quoted\n\n```\nx < y\n```')
    expect(out).toContain('<h3>Title</h3>')
    expect(out).toContain('<p>Some <strong>bold</strong> and <em>italic</em> and <code>code</code>.</p>')
    expect(out).toContain('<ul><li>one</li><li>two</li></ul>')
    expect(out).toContain('<ol><li>first</li><li>second</li></ol>')
    expect(out).toContain('<blockquote><p>quoted</p></blockquote>')
    expect(out).toContain('<pre><code>x &lt; y</code></pre>')
  })

  it('links only to web and mail addresses', () => {
    expect(html('[site](https://example.com) and [mail](mailto:a@example.com)')).toContain(
      '<a href="https://example.com" target="_blank" rel="noreferrer noopener">site</a>',
    )
    const bad = html('[click](javascript:alert(1)) [data](data:text/html,x)')
    expect(bad).not.toContain('<a')
    expect(bad.replace(/<[^>]+>/g, '')).toContain('[click](javascript:alert(1))')
  })

  it('shows raw HTML as text', () => {
    const out = html('<script>alert(1)</script> <img src=x onerror=alert(1)>')
    expect(out).not.toContain('<script')
    expect(out).not.toContain('<img')
    expect(out).toContain('&lt;script&gt;alert(1)&lt;/script&gt;')
  })

  it('keeps words with underscores as they are', () => {
    expect(html('snake_case_name')).toBe('<div class="formatted-text"><p>snake_case_name</p></div>')
  })

  it('joins the lines of a paragraph', () => {
    expect(blocks('one\ntwo\n\nthree')).toEqual([
      { kind: 'paragraph', text: 'one two' },
      { kind: 'paragraph', text: 'three' },
    ])
  })
})
