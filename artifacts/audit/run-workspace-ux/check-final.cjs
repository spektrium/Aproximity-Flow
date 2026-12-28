const assert = require('node:assert/strict')
const shots = require('./screenshots/final/geometry.json')
for (const [name, m] of Object.entries(shots)) {
  assert.equal(m.overflow, 0, name)
  assert.ok(m.toolbarOverflow.every(x => x === 0), name)
  assert.equal(m.crossings, 0, name)
  assert.deepEqual(m.endpointErrors, [], name)
  if (name.startsWith('fit-')) assert.deepEqual(m.pan, [0,0], name)
  if (/^chain-1\d{3}|^chain-2560/.test(name)) {
    assert.equal(m.zoom, '100%', name)
    assert.equal(m.rows, 1, name)
    assert.equal(m.labels.length, 5, name)
    assert.ok(m.labels.every(x => x.endsWith('1/1')), name)
    const [,,w,h] = m['.pipeline-graph']
    assert.equal(w, m['.run-workspace'][2], name)
    assert.ok(h >= 140 && h <= 165, name)
    assert.ok(m['.log-screen'][2] >= w * .95, name)
    assert.ok(m['.graph-job'][2] >= 160 && m['.graph-job'][2] <= 180, name)
    assert.equal(m['.graph-job'][3], 48, name)
    assert.equal(m['.graph-select svg'][2], 16, name)
  }
}
assert.ok(shots['chain-1366'].fullLines >= 10)
for (const [name,index] of [['bottom-min',0],['bottom-max',2]]) {
  const {split} = shots[name]
  assert.equal(split[1],split[index])
}
for (const app of ['light','dark']) {
  for (const choice of ['app','light','dark']) {
    const light = (choice === 'app' ? app : choice) === 'light'
    assert.equal(shots['app-'+app+'-'+choice].terminal,light ? 'rgb(255, 255, 255)' : 'rgb(18, 24, 38)')
  }
}
const matrix = require('./screenshots/final/matrix.json')
for (const key of ['top','partial','bottom','centered']) {
  const item = matrix['matrix-'+key]
  assert.equal(item.members,12)
  assert.equal(item.edges,14)
  assert.equal(item.crossings,0)
  assert.ok(item.errors.length === 12 && Math.max(...item.errors) <= 1)
}
const {delta,count,streams,history} = require('./screenshots/final/stress.json')
assert.deepEqual([delta,streams,history],[0,1,1])
assert.ok(count > 0 && count < 100)
const {before,after,zoom} = require('./screenshots/final/zoom.json')
assert.deepEqual([zoom,after.overflow,after.width*2],[2,0,before.width])
console.log(Object.keys(shots).length,'views, matrix, stress and browser zoom passed')
