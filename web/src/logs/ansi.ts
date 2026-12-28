export interface Span {
  text: string
  classes: string[]
}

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
    for (let i = 0; i < codes.length; i++) {
      const code = codes[i]
      if (code === 0) classes = []
      if (code === 1 || code === 22) {
        classes = classes.filter(name => name !== 'ansi-bold')
        if (code === 1) classes.push('ansi-bold')
      }
      // Unsupported extended colours consume their arguments as a unit.
      if (code === 38 || code === 48) {
        i += codes[i + 1] === 2 ? 4 : 2
        continue
      }
      if ((code >= 30 && code <= 37) || (code >= 90 && code <= 97) || code === 39) {
        classes = classes.filter(name => !name.startsWith('ansi-fg-'))
        if (code !== 39) classes.push(`ansi-fg-${code}`)
      }
      if ((code >= 40 && code <= 47) || (code >= 100 && code <= 107) || code === 49) {
        classes = classes.filter(name => !name.startsWith('ansi-bg-'))
        if (code !== 49) classes.push(`ansi-bg-${code}`)
      }
    }
  }
  if (offset < input.length) spans.push({ text: input.slice(offset), classes })
  return spans.length ? spans : [{ text: '', classes: [] }]
}
