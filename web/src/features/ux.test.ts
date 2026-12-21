import { describe, expect, it } from 'vitest'
import { permissionGroups } from '../composables/permissionGroups'
import { moduleDraft } from './moduleDraft'
import { takeStep, stageStep, insertStep } from './stepTransfer'
import type { ModuleDescriptor, ModuleField } from '../api/modules'
import { messages } from '../i18n/messages'

function descriptor(inputs:ModuleField[]):ModuleDescriptor {
  return {name:'check',namespace:'fs',version:'2.4.1',description:'',contexts:['local'],inputs,outputs:[],
    retry_safe:false,network:false,side_effect:'read',capabilities:null,secrets:null,executables:null,
    timeout:'step',privilege:'none',filesystem:'workspace',examples:null}
}
describe('module drafts',()=>{
  it('uses exact selectors and distinguishes omitted, empty, zero and false',()=>{
    const item = descriptor([{name:'flag',type:'boolean'},{name:'n',type:'integer',min:0},{name:'label',type:'string'}])
    expect(moduleDraft(item,{}).snippet).not.toContain('with:')
    const {snippet,issues} = moduleDraft(item,{flag:'false',n:'0',label:''})
    expect(issues).toEqual([])
    for (const part of ['fs.check@2.4.1','flag: false','"n": 0','label: ""']) expect(snippet).toContain(part)
    expect(moduleDraft(item,{n:'-1'}).issues).toEqual(['n'])
  })
  it('quotes multiline and YAML-like strings, preserves maps and arrays',()=>{
    const item = descriptor([{name:'note',type:'string'},{name:'list',type:'array'},{name:'map',type:'string_map'}])
    const {snippet} = moduleDraft(item,{note:'ok\n- uses: other',list:'true\n# text',map:'A=x=y'})
    expect(snippet).not.toContain('\n- uses: other')
    expect(snippet).toContain('"true"')
    expect(snippet).toContain('A: "x=y"')
  })
  it('never serializes secret literals and reports conflicting nested paths',()=>{
    const item = descriptor([{name:'auth',type:'object',required:true,properties:[
      {name:'password',type:'secret',conflicts:['key']},{name:'key',type:'secret'}]}])
    const {issues,snippet} = moduleDraft(item,{'auth.password':'literal','auth.key':'${{ secrets.KEY }}'})
    expect(snippet).not.toContain('literal')
    expect(snippet).toContain('${{ secrets.KEY }}')
    expect(issues).toContain('auth.password × auth.key')
    expect(moduleDraft(item,{}).issues).toContain('auth')
  })
  it('rejects invalid enum, unknown type, bounds and excessive list length',()=>{
    const item = descriptor([{name:'mode',type:'enum',enum:['one']},{name:'future',type:'unknown'},
      {name:'port',type:'integer',max:65535},{name:'tags',type:'array'}])
    expect(moduleDraft(item,{mode:'two',future:'test',port:'65536',tags:Array(33).fill('x').join('\n')}).issues)
      .toEqual(['mode','future','port','tags'])
  })
})
it('only consumes the staged step once for the right actor and project',()=>{
  stageStep('a','p','one')
  expect(takeStep('b','p')).toBeUndefined()
  expect(takeStep('a','p')).toBeUndefined()
  stageStep('a','p','two')
  expect(takeStep('a','q')).toBeUndefined()
  stageStep('a','p','three')
  expect(takeStep('a','p')).toBe('three')
  expect(takeStep('a','p')).toBeUndefined()
})
it('only inserts into a blank line and preserves indentation, comments and CRLF',()=>{
  expect(insertStep('  # note',0,'x')).toBeUndefined()
  expect(insertStep('a\r\n  \r\n# note',4,'x\n  y')).toBe('a\r\n  x\r\n    y\r\n# note')
})
it('preserves all grants including unfamiliar families',()=>{
  const ids=['project.read','pipeline.retry','job.manual.run','next.read','constructor']
  const groups=permissionGroups(ids)
  expect(groups.flatMap(g=>g.items)).toEqual(ids)
  expect(groups.at(-1)?.label).toBe('dashboard.other')
})
it('keeps both interface dictionaries aligned',()=>{
  expect(Object.keys(messages.en.ux).sort()).toEqual(Object.keys(messages.ru.ux).sort())
})

it('only embeds a remote-capable child inside ssh.session',()=>{
  const item = {...descriptor([]),namespace:'ssh',name:'session'}
  const child = {...descriptor([]),name:'remote'}
  expect(moduleDraft(item,{}, {item:child,draft:{}}).issues).toContain('steps')
  const nested = moduleDraft(item,{}, {item:{...child,contexts:['ssh']},draft:{}})
  expect(nested.snippet).toContain('steps:')
  expect(nested.snippet).toContain('fs.remote@2.4.1')
  expect(nested.issues).not.toContain('steps')
})
