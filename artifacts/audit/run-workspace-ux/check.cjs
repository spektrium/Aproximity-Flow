// Assert against saved browser measurements, independently of screenshot review.
const assert = require('node:assert/strict')
const data = require('./screenshots/after/geometry.json')
for (const [name, m] of Object.entries(data)) {
  assert.equal(m.overflow, 0, name)
  if (name.startsWith('fit-')) assert.deepEqual(m.pan, [0,0], name)
  if (!name.startsWith('chain-')) continue
  const graph = m['.pipeline-graph']
  const workspace = m['.run-workspace']
  const inspector = m['.job-inspector']
  assert.ok(Math.abs(graph[2]-workspace[2]) <= 4, name)
  assert.ok(inspector[1] >= graph[1]+graph[3], name)
  assert.ok(m['.log-screen'][2] >= workspace[2]*0.95, name)
  assert.equal(m.zoom, '100%', name)
  if (workspace[2] >= 900) {
    assert.equal(m.rows, 1, name)
    assert.equal(m['.graph-select svg'][2], 17, name)
    assert.equal(m['.graph-select strong'][4], '14px', name)
    assert.equal(m['.graph-select small'][4], '12px', name)
  }
}
assert.equal(data.logs['.pipeline-graph'], undefined)
assert.equal(data.collapsed['.job-inspector'], undefined)
assert.ok(data['jobs-1']['.pipeline-graph'][3] <= 180)
assert.ok(data['resize-bottom']['.pipeline-graph'][3] > data['chain-1440']['.pipeline-graph'][3])
assert.ok(data['resize-side']['.log-screen'][2] > data.side['.log-screen'][2])
console.log(Object.keys(data).length, 'measured views checked')
