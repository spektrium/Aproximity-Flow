// One navigation, one user, one project. Never serialize editor content to the URL.
let step: {actor:string;project:string;snippet:string} | undefined
export function stageStep(actor:string,project:string,snippet:string) {
  step = {actor,project,snippet}
}
export function takeStep(actor:string,project:string) {
  const pending = step
  step = undefined
  if (pending?.actor === actor && pending.project === project) return pending.snippet
}
export function clearStep() { step = undefined }

export function insertStep(source:string,offset:number,snippet:string) {
  const start = source.lastIndexOf('\n',offset-1)+1
  const end = source.indexOf('\n',offset)
  const indent = source.slice(start,end < 0 ? source.length : end).replace(/\r$/,'')
  if (!/^ *$/.test(indent)) return
  const nl = source.includes('\r\n') ? '\r\n' : '\n'
  const content = snippet.split('\n').map(line => indent+line).join(nl)
  return source.slice(0,start)+content+source.slice(start+indent.length)
}
