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

import {
  chainHopFormFromProxy,
  listChainSelectableProxies,
  withChainHopFieldChanged,
  withChainHopProxyPicked,
} from '../src/modules/browser/pages/proxyPool/helpers.chain.ts'

const clashVless = { proxyId: 'p-vless', proxyName: '落地 VLESS', proxyConfig: '- name: landing\n  type: vless\n  server: land.test\n  port: 443\n  uuid: 11111111-1111-1111-1111-111111111111\n  tls: true\n  network: ws\n  ws-opts:\n    path: /ws' }
const clashTrojan = { proxyId: 'p-trojan', proxyName: '前置 Trojan', proxyConfig: 'type: trojan\nserver: front.test\nport: 8443\npassword: trojan-pass\nsni: front.test' }
const clashSS = { proxyId: 'p-ss', proxyName: 'SS 节点', proxyConfig: 'type: ss\nserver: ss.test\nport: 8388\ncipher: aes-128-gcm\npassword: ss-pass' }
const socksProxy = { proxyId: 'p-socks', proxyName: '本机 SOCKS', proxyConfig: 'socks5://user:p%40ss@127.0.0.1:1080' }
const httpProxy = { proxyId: 'p-http', proxyName: '住宅 HTTP', proxyConfig: 'https://u:p@home.test:443' }
const chainProxy = { proxyId: 'p-chain', proxyName: '已有链', proxyConfig: prefix + encodeURIComponent(JSON.stringify({ hops: [first, second] })) }
const unsupportedHy2 = { proxyId: 'p-hy2', proxyName: 'HY2', proxyConfig: 'type: hysteria2\nserver: hy.test\nport: 443\npassword: x' }
const ssPlugin = { proxyId: 'p-ss-plugin', proxyName: 'SS 插件', proxyConfig: 'type: ss\nserver: ss.test\nport: 8388\ncipher: aes-128-gcm\npassword: ss-pass\nplugin: obfs' }
const nestedDialer = { proxyId: 'p-nested', proxyName: '嵌套', proxyConfig: 'type: vless\nserver: n.test\nport: 443\nuuid: 22222222-2222-2222-2222-222222222222\ndialer-proxy: other' }
const directProxy = { proxyId: '__direct__', proxyName: '直连', proxyConfig: 'direct://' }

const baseForm = () => ({
  proxyName: '',
  localPort: '',
  first: { protocol: 'http', server: '', port: '', username: '', password: '' },
  second: { protocol: 'http', server: '', port: '', username: '', password: '' },
})

test('pool proxies can be selected directly as chain hops like Clash dialer-proxy', () => {
  const form = baseForm()
  const picked = withChainHopProxyPicked(
    withChainHopProxyPicked(form, 'first', 'p-trojan', [clashTrojan, clashVless, socksProxy]),
    'second',
    'p-vless',
    [clashTrojan, clashVless, socksProxy],
  )
  assert.equal(picked.first.protocol, 'trojan')
  assert.equal(picked.first.server, 'front.test')
  assert.equal(picked.first.port, '8443')
  assert.equal(picked.first.password, 'trojan-pass')
  assert.deepEqual(picked.first.proxyRef, { proxyId: 'p-trojan', proxyName: '前置 Trojan' })
  assert.equal(picked.second.protocol, 'vless')
  assert.equal(picked.second.node.type, 'vless')
  assert.equal(picked.second.node.uuid, '11111111-1111-1111-1111-111111111111')
  assert.equal(picked.second.node['ws-opts'].path, '/ws')

  const result = decode(buildChainImportCandidate(picked).proxyConfig)
  assert.deepEqual(result.hops[0], {
    protocol: 'trojan', server: 'front.test', port: 8443, node: { type: 'trojan', server: 'front.test', port: 8443, password: 'trojan-pass', sni: 'front.test' },
    proxyRef: { proxyId: 'p-trojan', proxyName: '前置 Trojan' },
  })
  assert.equal(result.hops[1].node.server, 'land.test')
  assert.deepEqual(result.hops[1].proxyRef, { proxyId: 'p-vless', proxyName: '落地 VLESS' })

  // 重新打开编辑时保留“来自代理池”的引用信息
  const edit = toChainEditForm('test', parseChainSocks5Config(buildChainImportCandidate(picked).proxyConfig))
  assert.deepEqual(edit.first.proxyRef, { proxyId: 'p-trojan', proxyName: '前置 Trojan' })
  assert.deepEqual(edit.second.proxyRef, { proxyId: 'p-vless', proxyName: '落地 VLESS' })
})

test('plain http/socks5 pool proxies fill chain hop fields without a node', () => {
  const form = withChainHopProxyPicked(baseForm(), 'first', 'p-socks', [socksProxy])
  assert.equal(form.first.protocol, 'socks5')
  assert.equal(form.first.server, '127.0.0.1')
  assert.equal(form.first.port, '1080')
  assert.equal(form.first.username, 'user')
  assert.equal(form.first.password, 'p@ss')
  assert.equal(form.first.node, undefined)
  const first = decode(buildChainImportCandidate(withChainHopProxyPicked(form, 'second', 'p-http', [httpProxy])).proxyConfig).hops
  assert.deepEqual(first[0], { protocol: 'socks5', server: '127.0.0.1', port: 1080, username: 'user', password: 'p@ss', proxyRef: { proxyId: 'p-socks', proxyName: '本机 SOCKS' } })
  assert.equal(first[1].protocol, 'https')
  assert.equal(first[1].server, 'home.test')
})

test('only compatible pool proxies are offered as chain hops', () => {
  const proxies = [clashVless, clashTrojan, clashSS, socksProxy, httpProxy, chainProxy, unsupportedHy2, ssPlugin, nestedDialer, directProxy]
  assert.deepEqual(listChainSelectableProxies(proxies).map(p => p.proxyId), ['p-vless', 'p-trojan', 'p-ss', 'p-socks', 'p-http'])
  assert.deepEqual(listChainSelectableProxies(proxies, 'p-vless').map(p => p.proxyId), ['p-trojan', 'p-ss', 'p-socks', 'p-http'])
  for (const bad of [chainProxy, unsupportedHy2, ssPlugin, nestedDialer, directProxy]) {
    assert.throws(() => chainHopFormFromProxy(bad))
  }
  assert.throws(() => withChainHopProxyPicked(baseForm(), 'first', 'p-chain', proxies))
  assert.throws(() => withChainHopProxyPicked(baseForm(), 'first', 'missing', proxies))
  // 编辑自身时不能把自己选成前置
  assert.throws(() => withChainHopProxyPicked(baseForm(), 'first', 'p-vless', proxies, 'p-vless'))
})

test('manual edits detach the pool reference and clearing keeps the filled values', () => {
  const picked = withChainHopProxyPicked(baseForm(), 'first', 'p-socks', [socksProxy])
  const edited = withChainHopFieldChanged(picked, 'first', 'server', '10.0.0.2')
  assert.equal(edited.first.server, '10.0.0.2')
  assert.equal(edited.first.proxyRef, undefined)
  const cleared = withChainHopProxyPicked(picked, 'first', '', [socksProxy])
  assert.equal(cleared.first.proxyRef, undefined)
  assert.equal(cleared.first.server, '127.0.0.1')
  assert.equal(cleared.first.port, '1080')
})

test('JSON import keeps proxyRef metadata without breaking legacy payloads', () => {
  const { form } = parseChainImportJSON(JSON.stringify({ hops: [{ ...first, proxyRef: { proxyId: 'p-1', proxyName: '节点1' } }, second] }))
  assert.deepEqual(form.first.proxyRef, { proxyId: 'p-1', proxyName: '节点1' })
  assert.equal(form.second.proxyRef, undefined)
  assert.deepEqual(decode(buildChainImportCandidate(form).proxyConfig).hops[0], { ...first, proxyRef: { proxyId: 'p-1', proxyName: '节点1' } })
})

test('plain proxies with password but no username are never offered as chain hops', () => {
  const broken = { proxyId: 'p-broken', proxyName: '只有密码', proxyConfig: 'socks5://:secret@host.test:1080' }
  assert.equal(listChainSelectableProxies([broken]).length, 0)
  assert.throws(() => chainHopFormFromProxy(broken), /没有账号/)
  assert.throws(() => withChainHopProxyPicked(baseForm(), 'first', 'p-broken', [broken]))
})

test('plain proxies keep default ports and IPv6 hosts when picked as chain hops', () => {
  const httpsNoPort = { proxyId: 'p-https', proxyName: 'HTTPS 默认端口', proxyConfig: 'https://u:p@home.test' }
  const httpNoPort = { proxyId: 'p-http80', proxyName: 'HTTP 默认端口', proxyConfig: 'http://home.test' }
  const ipv6 = { proxyId: 'p-v6', proxyName: 'IPv6', proxyConfig: 'socks5://u:p@[2001:db8::1]:1080' }
  const httpsHop = chainHopFormFromProxy(httpsNoPort)
  assert.equal(httpsHop.port, '443')
  assert.equal(httpsHop.protocol, 'https')
  assert.equal(chainHopFormFromProxy(httpNoPort).port, '80')
  const v6Hop = chainHopFormFromProxy(ipv6)
  assert.equal(v6Hop.server, '2001:db8::1')
  assert.equal(v6Hop.port, '1080')
  assert.equal(v6Hop.username, 'u')
  const form = withChainHopProxyPicked(baseForm(), 'first', 'p-v6', [ipv6])
  form.second = { protocol: 'socks5', server: 'two.test', port: '1080', username: '', password: '' }
  const hops = decode(buildChainImportCandidate(form).proxyConfig).hops
  assert.equal(hops[0].server, '2001:db8::1')
})

