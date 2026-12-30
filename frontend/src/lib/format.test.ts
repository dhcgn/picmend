import assert from 'node:assert/strict'
import { test } from 'node:test'
import { crop } from './format.ts'

test('a tile is centered on the spot and never leaves the photo', () => {
  for (const ratio of [1.5, 1, 0.7]) for (const zoom of [1, 3, 12]) for (const x of [0, 0.3, 0.5, 1]) for (const y of [0, 0.6, 1]) {
    const { photo, part } = crop(ratio, { x, y }, zoom), e = 1e-9
    assert.ok(photo.left <= 0 && photo.top <= 0 && photo.left + photo.width >= 1 - e && photo.top + photo.height >= 1 - e)
    assert.ok(part.left >= 0 && part.top >= 0 && part.left + part.width <= 1 + e && part.top + part.height <= 1 + e)
    // The tile is square in the photo too.
    assert.ok(Math.abs(part.width * ratio - part.height) < e)
  }
  const { part } = crop(1.5, { x: 0.3, y: 0.6 }, 4)
  assert.ok(Math.abs(part.left + part.width / 2 - 0.3) < 1e-9 && Math.abs(part.top + part.height / 2 - 0.6) < 1e-9)
})
