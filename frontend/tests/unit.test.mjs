import { describe, test } from 'node:test'
import assert from 'node:assert/strict'
import { MAX_INT32, newKey, post } from '../src/api/operation.ts'
import { formatCountdown, formatRestockItems } from '../src/orders/restock.ts'

describe('restock formatting', () => {
  test('formatCountdown formats mm:ss and clamps negatives', () => {
    assert.equal(formatCountdown(0), '00:00')
    assert.equal(formatCountdown(-5), '00:00')
    assert.equal(formatCountdown(59), '00:59')
    assert.equal(formatCountdown(65), '01:05')
    assert.equal(formatCountdown(3605), '60:05')
  })

  test('formatRestockItems joins item names and added counts', () => {
    assert.equal(
      formatRestockItems([
        { item_id: 'potion-1', name: 'Зелье лечения', added: 2, stock: 5 },
        { item_id: 'gear-1', name: 'Факел', added: 1, stock: 3 }
      ]),
      'Зелье лечения +2, Факел +1'
    )
  })
})

describe('operation helpers', () => {
  test('newKey returns 32-char hex string and MAX_INT32 matches int32 max', () => {
    const a = newKey()
    const b = newKey()
    assert.match(a, /^[0-9a-f]{32}$/)
    assert.notEqual(a, b)
    assert.equal(MAX_INT32, 2_147_483_647)
  })

  test('post returns unauthorized on 401 without treating it as unknown', async t => {
    const originalFetch = globalThis.fetch
    t.after(() => { globalThis.fetch = originalFetch })
    globalThis.fetch = async () => new Response('{"code":"unauthorized"}', {
      status: 401,
      headers: { 'Content-Type': 'application/json' }
    })
    const res = await post('/api/v1/orders', {}, 'bad', () => ({ ok: true }))
    assert.deepEqual(res, { kind: 'unauthorized' })
  })

  test('post safely returns unknown on null JSON body', async t => {
    const originalFetch = globalThis.fetch
    t.after(() => { globalThis.fetch = originalFetch })
    globalThis.fetch = async () => new Response('null', {
      status: 200,
      headers: { 'Content-Type': 'application/json' }
    })
    const res = await post('/api/v1/orders', {}, 'bad', body => ({ ok: Boolean(body.ok) }))
    assert.deepEqual(res, { kind: 'unknown' })
  })
})
