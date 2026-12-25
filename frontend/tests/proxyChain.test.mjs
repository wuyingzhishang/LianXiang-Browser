import { test } from 'node:test'
import assert from 'node:assert/strict'
import { buildChainImportCandidate, parseChainImportJSON, toChainImportForm } from '../src/modules/browser/pages/proxyPool/helpers.chain.ts'
import { buildChainImportCandidate as importFromModal, parseProxyInfo } from '../src/modules/browser/components/ProxyImportModal.helpers.ts'
import { buildChainProxyConfig, formatProxyConfigForDisplay, parseChainSocks5Config, toChainEditForm } from '../src/modules/browser/components/ProxyPickerModal.helpers.ts'

const prefix = 'chain+socks5://'
const first = { protocol: 'https', server: 'one.test', port: 443, username: 'test', password: 'a+b %' }
const second = { protocol: 'socks5', server: 'two.test', port: 1080 }
const decode = value => JSON.parse(decodeURIComponent(value.slice(prefix.length)))

test('all save paths convert legacy chains to hops only without losing HTTPS', () => {
  const legacy = prefix + encodeURIComponent(JSON.stringify({ first, second, localPort: 10234 }))
  const form = toChainImportForm('test', legacy)
  const picker = toChainEditForm('test', parseChainSocks5Config(legacy))
  for (const value of [buildChainImportCandidate(form).proxyConfig, importFromModal(form).proxyConfig, buildChainProxyConfig(picker)]) {
    assert.deepEqual(decode(value), { hops: [first, second], localPort: 10234 })
    assert.equal(parseProxyInfo(value).port, 1080)
  }
})

test('JSON import and picker edit retain all hops and update the nested Clash node', () => {
  const node = { type: 'vless', server: 'middle.test', port: 443, uuid: 'old', 'ws-opts': { path: '/test' } }
  const { form } = parseChainImportJSON(JSON.stringify({ hops: [first, { node }, second] }))
  const { proxyConfig } = buildChainImportCandidate(form)
  const edit = toChainEditForm('test', parseChainSocks5Config(proxyConfig))
  edit.second = { ...edit.second, server: 'new.test', port: '8443', password: 'updated' }
  const value = buildChainProxyConfig(edit)
  const result = decode(value)
  assert.deepEqual(Object.keys(result), ['hops'])
  assert.deepEqual(result.hops[0], first)
  assert.deepEqual(result.hops[1].node, { ...node, server: 'new.test', port: 8443, uuid: 'updated' })
  assert.deepEqual(result.hops[2], second)
  assert.equal(formatProxyConfigForDisplay(value), 'one.test → new.test → two.test')
})

test('invalid chains cannot silently fall back to another protocol or shorter chain', () => {
  for (const payload of [{ first, second, hops: [first, second] }, { hops: [first] }, { hops: [first, { ...second, protocol: 'unknown' }] }]) {
    assert.throws(() => parseChainImportJSON(JSON.stringify(payload)))
  }
})
