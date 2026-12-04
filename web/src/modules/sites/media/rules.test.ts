import { describe, expect, it } from 'vitest'
import { altText, fileNameProblem, kindLabel, mediumAddress, mediumFacts, sizeText } from './rules.ts'
import { mediumThumbHref } from './api.ts'

describe('media rules', () => {
  it('says what a file is in words', () => {
    expect(kindLabel('application/pdf')).toBe('PDF document')
    expect(kindLabel('image/x-new')).toBe('Image')
    expect(kindLabel('application/x-other')).toBe('File')
  })

  it('writes sizes and facts for people', () => {
    expect(sizeText(512)).toBe('512 bytes')
    expect(sizeText(839680)).toBe('820 KB')
    expect(sizeText(3565158)).toBe('3.4 MB')
    expect(mediumFacts({ type: 'image/png', size: 2048, width: 640, height: 480 })).toBe('PNG image · 2 KB · 640 × 480')
    expect(mediumFacts({ type: 'text/csv', size: 10 })).toBe('Table (CSV) · 10 bytes')
  })

  it('builds the address websites use', () => {
    expect(mediumAddress('https://cms.example.com', 'blog', { id: 'abc', name: 'Team photo.png' })).toBe(
      'https://cms.example.com/content/blog/media/abc/Team%20photo.png',
    )
  })

  it('picks the alternative text of a language, else any', () => {
    expect(altText({ name: 'a.png', alt: { de: 'Hund', en: 'Dog' } }, 'en')).toBe('Dog')
    expect(altText({ name: 'a.png', alt: { de: 'Hund' } }, 'en')).toBe('Hund')
    expect(altText({ name: 'a.png', alt: {} }, 'en')).toBe('')
  })

  it('checks file names', () => {
    expect(fileNameProblem(' ')).toBe('Enter a file name.')
    expect(fileNameProblem('a/b.png')).toBe('A file name has no slashes.')
    expect(fileNameProblem('team.png')).toBeNull()
  })
})

describe('mediumThumbHref', () => {
  it('asks for a smaller copy of images the server can resize', () => {
    expect(mediumThumbHref('blog', { id: 'm1', type: 'image/jpeg' })).toBe('/api/sites/blog/media/m1/file?w=640&format=webp')
    expect(mediumThumbHref('blog', { id: 'm2', type: 'image/svg+xml' })).toBe('/api/sites/blog/media/m2/file')
    expect(mediumThumbHref('blog', { id: 'm3', type: 'image/gif' })).toBe('/api/sites/blog/media/m3/file')
  })
})
