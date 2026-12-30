import assert from 'node:assert/strict'
import { test } from 'node:test'
import { rank, twice, winners } from './blind.ts'

test('every picture is shown twice, never twice in a row', () => {
  for (let n = 1; n < 8; n++) for (let i = 0; i < 300; i++) {
    const list = Array.from({ length: n }, (_, k) => k), order = twice(list)
    assert.deepEqual([...order].sort((a, b) => a - b), list.flatMap((k) => [k, k]))
    if (n > 1) order.forEach((k, at) => assert.notEqual(k, order[at + 1]))
  }
})

test('averages, order and ties', () => {
  const answers = [['p', 'a', 2], ['p', 'b', 5], ['p', 'a', 3], ['p', 'b', 4], ['q', 'a', 3], ['q', 'b', 3]]
    .map(([photo, model, score]) => ({ item: { photo: photo as string, model: model as string }, score: score as number }))
  assert.deepEqual(rank(answers, (i) => i.model).map((r) => [r.name, r.average, r.scores]), [['b', 4, [5, 4, 3]], ['a', 8 / 3, [2, 3, 3]]])
  assert.deepEqual(winners(answers, (i) => i.photo, (i) => i.model), { found: [{ photo: 'p', model: 'b' }], ties: 1 })
})
