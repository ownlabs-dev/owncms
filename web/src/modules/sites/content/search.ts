// Searching a site's entries: the words of a search as the server reads them, and which parts of a snippet
// match, to mark them.

const WORD = /[\p{L}\p{N}\p{M}]+/gu

// A word as the server compares it: lowercase and without accents ("Café" is "cafe").
function fold(word: string): string {
  return word.normalize('NFD').replace(/\p{Mn}/gu, '').toLowerCase().normalize('NFC')
}

// The words of a search: letters and digits; signs such as quotes or * don't count.
export function searchWords(text: string): string[] {
  const words: string[] = []
  for (const match of text.matchAll(WORD)) {
    const word = fold(match[0])
    if (word && !words.includes(word)) words.push(word)
  }
  return words
}

export type SnippetPart = { text: string; match: boolean }

// A snippet in parts, the words that start with a word of the search marked as matches.
export function markMatches(snippet: string, words: string[]): SnippetPart[] {
  const parts: SnippetPart[] = []
  let at = 0
  for (const found of snippet.matchAll(WORD)) {
    const word = fold(found[0])
    if (!words.some((w) => word.startsWith(w))) continue
    const start = found.index ?? 0
    if (start > at) parts.push({ text: snippet.slice(at, start), match: false })
    parts.push({ text: found[0], match: true })
    at = start + found[0].length
  }
  if (at < snippet.length) parts.push({ text: snippet.slice(at), match: false })
  return parts
}
