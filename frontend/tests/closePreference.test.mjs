import assert from 'node:assert/strict'
import { test } from 'node:test'

const key = 'app-close-action'
const blocked = () => { throw new Error('storage blocked') }

async function fixture(t, action) {
  const data = new Map([[key, action]])
  const storage = {
    getItem: name => data.get(name),
    setItem: (name, value) => data.set(name, value),
    removeItem: name => data.delete(name),
  }
  const previous = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')
  Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: storage })
  t.after(() => {
    if (previous) Object.defineProperty(globalThis, 'localStorage', previous)
    else delete globalThis.localStorage
  })
  const prefs = await import(`../src/modules/settings/closePreference.ts?test=${encodeURIComponent(t.name)}`)
  return { ...prefs, storage, data }
}

test('a failed remembered action returns to asking in memory and on disk', async t => {
  const { data, useClosePreference, saveClosePreference, resetFailedClosePreference } = await fixture(t, 'ask')
  for (const action of ['tray', 'app-only', 'app-and-browser']) {
    assert.equal(saveClosePreference(action), true)
    assert.equal(resetFailedClosePreference(action), 'saved')
    assert.equal(useClosePreference.getState().action, 'ask')
    assert.equal(data.get(key), 'ask')
  }
})

test('a late failure does not overwrite a different selection', async t => {
  const { data, useClosePreference, saveClosePreference, resetFailedClosePreference } = await fixture(t, 'app-only')
  saveClosePreference('tray')
  assert.equal(resetFailedClosePreference('app-only'), 'unchanged')
  assert.equal(data.get(key), 'tray')
  assert.equal(useClosePreference.getState().action, 'tray')
})

test('reset can remove the old preference if writing fails', async t => {
  const { data, storage, saveClosePreference, useClosePreference } = await fixture(t, 'tray')
  storage.setItem = blocked
  assert.equal(saveClosePreference('ask'), true)
  assert.equal(data.has(key), false)
  assert.deepEqual(useClosePreference.getState(), { action: 'ask', resetPending: false })
})

test('blocked storage keeps asking this session and allows retrying the reset', async t => {
  const { data, storage, useClosePreference, resetFailedClosePreference, saveClosePreference } = await fixture(t, 'app-only')
  const write = storage.setItem
  storage.setItem = storage.removeItem = blocked
  assert.equal(resetFailedClosePreference('app-only'), 'temporary')
  assert.equal(data.get(key), 'app-only')
  assert.equal(saveClosePreference('tray'), false)
  assert.deepEqual(useClosePreference.getState(), { action: 'ask', resetPending: true })
  storage.setItem = write
  assert.equal(saveClosePreference('ask'), true)
  assert.equal(data.get(key), 'ask')
  assert.equal(useClosePreference.getState().resetPending, false)
})
