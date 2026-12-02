export interface Span {
  text: string
  classes: string[]
}

const allowed = new Set([0, 1, 30, 31, 32, 33, 34, 35, 36, 37, 90, 91, 92, 93, 94, 95, 96, 97])

export function parseAnsi(input: string): Span[] {
  const spans: Span[] = []
  let classes: string[] = []
  let text = ''
  const flush = () => {
    if (text) spans.push({ text, classes: [...classes] })
    text = ''
  }
  for (let i = 0; i < input.length; i += 1) {
    if (input[i] === '\u001b' && input[i + 1] === '[') {
      const end = input.indexOf('m', i + 2)
      if (end === -1) break
      flush()
      const codes = input.slice(i + 2, end).split(';').map((code) => Number(code || 0))
      if (codes.includes(0)) classes = []
      classes = classes.filter((name) => name !== 'ansi-bold')
      for (const code of codes) {
        if (!allowed.has(code)) continue
        if (code === 1) classes.push('ansi-bold')
        if (code >= 30) classes = classes.filter((name) => !name.startsWith('ansi-fg-')).concat(`ansi-fg-${code}`)
      }
      i = end
      continue
    }
    if (input[i] !== '\u001b') text += input[i]
  }
  flush()
  return spans.length ? spans : [{ text: '', classes: [] }]
}
