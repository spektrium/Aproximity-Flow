export interface Span {
  text: string
  classes: string[]
}

const allowed = new Set([0, 1, 30, 31, 32, 33, 34, 35, 36, 37, 90, 91, 92, 93, 94, 95, 96, 97])

function terminalControls() {
  // CSI, OSC, and remaining standalone escapes. Preserve tabs, CR and LF.
  return new RegExp(String.raw`\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\)|[ -/]*[0-~])|\x1b`, 'g')
}

export function stripTerminalControls(text: string) {
  return text.replace(terminalControls(), '')
}

export function parseAnsi(input: string): Span[] {
  const spans: Span[] = []
  let classes: string[] = []
  let offset = 0
  for (const match of input.matchAll(terminalControls())) {
    if (match.index > offset) spans.push({ text: input.slice(offset, match.index), classes: [...classes] })
    const sequence = match[0]
    offset = match.index + sequence.length
    if (!sequence.startsWith('\x1b[') || !sequence.endsWith('m')) continue
    const codes = sequence.slice(2, -1).split(';').map(code => Number(code || 0))
    if (codes.includes(0)) classes = []
    classes = classes.filter(name => name !== 'ansi-bold')
    for (const code of codes) {
      if (!allowed.has(code)) continue
      if (code === 1) classes.push('ansi-bold')
      if (code >= 30) classes = classes.filter(name => !name.startsWith('ansi-fg-')).concat(`ansi-fg-${code}`)
    }
  }
  if (offset < input.length) spans.push({ text: input.slice(offset), classes })
  return spans.length ? spans : [{ text: '', classes: [] }]
}
