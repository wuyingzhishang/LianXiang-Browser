import { test } from 'node:test'
import assert from 'node:assert/strict'
import { findExitIpConflicts, recentIpHealth, PROXY_IP_HEALTH_RESULT_MAX_AGE_MS } from '../src/modules/browser/pages/proxyPool/proxyExitIp.ts'

const now = Date.parse('2026-12-27T11:00:00Z')
const result = (proxyId, ip, age = 0, ok = true) => ({
  proxyId, ip, ok, updatedAt: new Date(now - age).toISOString(),
})
const node = (id, ip, age = 0) => ({
  proxyId: id, proxyName: '节点 ' + id, proxyConfig: 'https://private.example',
  lastIPHealthJson: JSON.stringify(result(id, ip, age)),
})
const profile = (profileId, proxyId, proxyMode = 'fixed') => ({
  profileId, profileName: '实例 ' + profileId, proxyId, proxyMode,
})

test('重复出口按 IP 聚合节点和实例，忽略直连、已删除实例和未确定节点的分组', () => {
  const proxies = [
    node('a', '203.0.113.7'), node('b', ' 203.0.113.7 '), node('c', '203.0.113.8'),
    { ...node('__direct__', '203.0.113.7'), proxyConfig: 'direct://' },
  ]
  const bindings = [
    profile('1', 'a'), profile('1', 'a'), profile('2', 'B'), profile('3', 'b', 'dynamic'),
    profile('4', 'b', 'local'), profile('5', 'group'), { ...profile('6', 'a'), deletedAt: 'yesterday' },
  ]
  const { groups, byProxy } = findExitIpConflicts(proxies, bindings, recentIpHealth(proxies, {}, now))
  assert.equal(groups.size, 1)
  const group = groups.get('203.0.113.7')
  assert.equal(group.profileCount, 2)
  assert.deepEqual(group.nodes.map(n => n.profiles), [['实例 1'], ['实例 2']])
  assert.equal(byProxy.get('a'), byProxy.get('b'))
  assert.equal(byProxy.size, 2)
  assert.doesNotMatch(JSON.stringify(group), /private\.example/)
})

test('运行中的分组和临时代理仅统计实际节点，临时直连和停止的分组不计入', () => {
  const proxies = [node('a', '203.0.113.7'), node('b', '203.0.113.8')]
  const profiles = [
    { ...profile('1', '', 'dynamic'), running: true, activeProxyId: 'a' },
    { ...profile('2', 'virtual'), running: true, activeProxyId: 'A' },
    { ...profile('3', 'b'), running: true, activeProxyId: 'a' },
    { ...profile('4', 'a'), running: true },
    { ...profile('5', '', 'dynamic'), running: false, activeProxyId: 'a' },
    profile('6', 'b'),
  ]
  const { byProxy } = findExitIpConflicts(proxies, profiles, recentIpHealth(proxies, {}, now))
  assert.deepEqual(byProxy.get('a').nodes[0].profiles, ['实例 1', '实例 2', '实例 3'])
  assert.equal(byProxy.has('b'), false)
})

test('同一节点有多个固定绑定也提醒，单实例或无检测结果不提醒', () => {
  const proxies = [node('a', '203.0.113.7')]
  const health = recentIpHealth(proxies, {}, now)
  const bindings = [profile('1', 'A', ''), profile('2', 'a')]
  assert.equal(findExitIpConflicts(proxies, bindings, health).byProxy.get('a').profileCount, 2)
  assert.equal(findExitIpConflicts(proxies, bindings.slice(0, 1), health).groups.size, 0)
  assert.equal(findExitIpConflicts(proxies, bindings, {}).groups.size, 0)
})

test('数据库与页面缓存按每个节点的检测时间合并，忽略无效、过期、时间超前和已删除的记录', () => {
  const proxies = [
    node('a', '203.0.113.8'), node('b', '203.0.113.7', 1_000), node('c', '203.0.113.7', PROXY_IP_HEALTH_RESULT_MAX_AGE_MS + 1),
    { proxyId: 'bad', lastIPHealthJson: '{' }, node('future', '203.0.113.7', -61_000),
    { ...node('d', '203.0.113.7'), lastIPHealthJson: JSON.stringify(result('other', '203.0.113.7')) },
  ]
  const health = recentIpHealth(proxies, {
    a: result('a', '203.0.113.7', 2_000), b: result('b', '', 0, false),
    missing: result('missing', '203.0.113.7'),
  }, now)
  assert.deepEqual(Object.keys(health), ['a', 'b'])
  assert.equal(health.a.ip, '203.0.113.8')
  assert.equal(health.b.ok, false)
  assert.equal(findExitIpConflicts(proxies, [], health).groups.size, 0)
})

test('刷新出口或检测失败后清除旧冲突，包括同秒返回的检测结果', () => {
  const proxies = [node('a', '203.0.113.7'), node('b', '203.0.113.7')]
  const count = b => findExitIpConflicts(proxies, [], recentIpHealth(proxies, { b }, now)).groups.size
  assert.equal(count(undefined), 1)
  assert.equal(count(result('b', '203.0.113.8')), 0)
  assert.equal(count(result('b', '203.0.113.7', 0, false)), 0)
})

test('识别等价 IPv6 和 IPv4 映射，忽略非法地址、占位和未指定地址', () => {
  const ips = ['2001:DB8:0000:0:0:0:0:1', '2001:db8::1', '::ffff:203.0.113.7', '203.0.113.7',
    ...['', 'N/A', 'host.example', '255.256.0.0', '0.0.0.0', '::', 'bad::1::2', '1.2.3', '1.2.3.4:8080'].flatMap(ip => [ip, ip])]
  const proxies = ips.map((ip, i) => node(String(i), ip))
  const { groups } = findExitIpConflicts(proxies, [], recentIpHealth(proxies, {}, now))
  assert.deepEqual([...groups.keys()], ['2001:db8::1', '203.0.113.7'])
})
