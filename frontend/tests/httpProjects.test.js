import test from 'node:test'
import assert from 'node:assert/strict'
import { createHttpProjectRepository } from '../src/channel/httpProjects.js'
import { formatCents, lineCents, quoteCents } from '../src/channel/quoteMoney.js'
import { createWriteJournal } from '../src/live/writeJournal.js'
import { createProjectWriteJournal } from '../src/live/projectWrites.js'

const base = '/api/channel/v1/projects'

test('creates a project from plain HTTP and retains its request ID when the response is lost', async t => {
  t.mock.method(globalThis.crypto, 'randomUUID', () => {
    throw new Error('randomUUID is unavailable on HTTP')
  })
  const entries = new Map()
  const storage = {
    getItem: key => entries.get(key) ?? null,
    setItem: (key, value) => entries.set(key, value),
    removeItem: key => entries.delete(key),
  }
  const sent = []
  const repo = createHttpProjectRepository(async (path, { body }) => {
    sent.push({ path, body })
    if (sent.length === 1) throw new Error('response lost')
    return { id: 'P1' }
  })
  const execute = job => repo.create(job.input, job.requestId)
  const journal = createWriteJournal('project-write', execute, storage)
  await assert.rejects(journal.run('create', { title: 'ERP' }), /response lost/)
  assert.match(sent[0].body.requestId, /^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/)
  assert.deepEqual(await createWriteJournal('project-write', execute, storage).retry(), { id: 'P1' })
  assert.deepEqual(sent[0], sent[1])
  assert.equal(entries.size, 0)
})

test('customer quote actions keep the original request ID when browser storage is blocked', async () => {
  const blocked = {
    getItem: () => null,
    setItem: () => { throw new Error('storage blocked') },
  }
  for (const [action, payload] of [
    ['reviseSales', { note: '请调整报价' }],
    ['confirmSales', { quoteId: '4' }],
  ]) {
    const sent = []
    const repo = createHttpProjectRepository(async (path, { body }) => {
      sent.push({ path, body })
      if (sent.length === 1) throw new Error('response lost')
      return { id: 'P1' }
    })
    const journal = createProjectWriteJournal(repo, 'customer-1', 'user-1', blocked)
    await assert.rejects(journal.run(action, { id: 'P1', revision: 6, payload }), /response lost/)
    assert.match(journal.state.error, /只保留在当前页面/)
    assert.equal(sent[0].path, base + '/P1/actions/' + action)
    assert.deepEqual(sent[0].body, { revision: 6, payload, requestId: journal.state.job.requestId })
    await journal.retry()
    assert.deepEqual(sent[0], sent[1])
    assert.equal(journal.state.job, null)
    await assert.rejects(journal.run('create', { payload: { title: 'ERP' } }), /storage blocked/)
    assert.equal(sent.length, 2)
  }
})

test('formats stored quote totals and multiplies unit prices without fractional drift', () => {
  assert.equal(formatCents(lineCents({ quantity: 3, unitPrice: '125.05' })), '¥375.15')
  assert.equal(formatCents(quoteCents('90071992547409.91')), '¥90,071,992,547,409.91')
  assert.equal(quoteCents('150.02') - quoteCents('150.01'), 1n)
})

test('collects cursor pages and returns the organization-scoped detail unchanged', async () => {
  const seen = []
  const detail = { id: 'P/1', salesQuotes: [] }
  const repo = createHttpProjectRepository(async path => {
    seen.push(path)
    if (path.endsWith('/P%2F1')) return detail
    const after = new URL(path, 'https://example.invalid').searchParams.get('after')
    return after === null
      ? { items: [detail], next_cursor: 'page/+2' }
      : { items: [detail, { id: 'P2' }], next_cursor: null }
  })
  assert.deepEqual(await repo.list(), [detail, { id: 'P2' }])
  assert.equal(await repo.get('P/1'), detail)
  assert.deepEqual(seen, [base + '?limit=50', base + '?limit=50&after=page%2F%2B2', base + '/P%2F1'])
})

test('serializes quote prices without rewriting input or silently rounding extra precision', async () => {
  const sent = []
  const repo = createHttpProjectRepository(async (path, options) => { sent.push([path, options]); return { id: 'P' } })
  const lines = [{ quantity: 2, unitPrice: 8.3 }, { quantity: 1, unitPrice: '0.05' }]
  const quote = { lines, validUntil: '2027-01-01' }
  await repo.act('P', 'channelQuote', quote, 8)
  const [path, { method, body }] = sent[0]
  assert.equal(path, base + '/P/actions/channelQuote')
  assert.equal(method, 'POST')
  assert.match(body.requestId, /^[a-f\d-]{36}$/i)
  assert.equal(body.revision, 8)
  assert.deepEqual(body.payload.lines.map(line => line.unitPrice), ['8.30', '0.05'])
  assert.equal(lines[0].unitPrice, 8.3)
  assert.throws(() => repo.act('P', 'salesQuote', { lines: [{ unitPrice: '8.333' }] }, 9), /单价/)
  assert.equal(sent.length, 1)
})

test('reuses client request IDs on a retry, preserves conflicts and does not fall back to local records', async () => {
  const sent = []
  const failure = Object.assign(new Error('revision conflict'), { status: 409 })
  const repo = createHttpProjectRepository(async (path, options) => {
    sent.push({ path, ...options })
    if (sent.length === 1 || path.endsWith('/actions/placeOrder')) throw failure
    return { id: 'P', revision: 1 }
  })
  await assert.rejects(repo.create({ title: 'ERP' }), error => error === failure && Boolean(error.requestId))
  const key = failure.requestId
  assert.deepEqual(await repo.create({ title: 'ERP' }, key), { id: 'P', revision: 1 })
  assert.deepEqual(sent[0], sent[1])
  assert.deepEqual(sent[0].body, { title: 'ERP', requestId: key })
  await assert.rejects(repo.act('P', 'placeOrder', { quoteId: 'Q1' }, 4, 'same-request'), { status: 409, requestId: 'same-request' })
  assert.deepEqual(sent[2].body, { revision: 4, payload: { quoteId: 'Q1' }, requestId: 'same-request' })
})

test('rejects a repeated cursor rather than looping indefinitely', async () => {
  let calls = 0
  const repo = createHttpProjectRepository(async () => { calls++; return { items: [], next_cursor: 'loop' } })
  await assert.rejects(repo.list(), /游标无效/)
  assert.equal(calls, 2)
})
