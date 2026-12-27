import type { BrowserProfile, BrowserProxy, ProxyIPHealthResult } from '../../types'

export const PROXY_IP_HEALTH_RESULT_MAX_AGE_MS = 12 * 60 * 60 * 1000

type HealthMap = Record<string, ProxyIPHealthResult>
export type ProfileBinding = Pick<BrowserProfile, 'profileId' | 'profileName' | 'proxyId' | 'proxyMode' | 'deletedAt' | 'running' | 'activeProxyId'>

export interface ExitIpConflict {
  ip: string
  nodes: { id: string; name: string; updatedAt: string; profiles: string[] }[]
  profileCount: number
}

// 用每个节点自己的检测时间，避免其他节点更新后延长旧记录的有效期。
export function recentIpHealth(proxies: BrowserProxy[], cache: HealthMap, now = Date.now()): HealthMap {
  const health: HealthMap = Object.create(null)
  for (const { proxyId, lastIPHealthJson } of proxies) {
    let latest = -Infinity
    const consider = (record?: ProxyIPHealthResult) => {
      if (!record || record.proxyId !== proxyId || typeof record.ok !== 'boolean' || typeof record.updatedAt !== 'string') return
      if (record.ok && typeof record.ip !== 'string') return
      const time = Date.parse(record.updatedAt)
      if (!Number.isFinite(time) || time < latest || time > now + 60_000 || now - time > PROXY_IP_HEALTH_RESULT_MAX_AGE_MS) return
      latest = time
      health[proxyId] = record
    }
    if (lastIPHealthJson) {
      try {
        consider(JSON.parse(lastIPHealthJson))
      } catch {
        // 损坏的历史记录不影响其他节点。
      }
    }
    // 秒级时间戳相同时优先使用当前页面的结果，失败也应覆盖先前成功。
    consider(cache[proxyId])
  }
  return health
}

function canonicalIp(value: string): string {
  if (typeof value !== 'string') return ''
  const ip = value.trim()
  if (!ip.includes(':')) {
    const parts = ip.split('.')
    if (parts.length !== 4 || ip === '0.0.0.0') return ''
    return parts.every(part => /^(0|[1-9]\d{0,2})$/.test(part) && Number(part) < 256) ? ip : ''
  }
  // 浏览器 URL 解析器可验证 IPv6 并统一其大小写、前导零和压缩表示。
  if (!/^[a-f\d:.]+$/i.test(ip)) return ''
  try {
    const host = new URL(`http://[${ip}]/`).hostname.slice(1, -1)
    const mapped = /^::ffff:([a-f\d]+):([a-f\d]+)$/.exec(host)
    if (mapped) {
      const [a, b] = mapped.slice(1).map(word => parseInt(word, 16))
      return a || b ? [a >> 8, a & 255, b >> 8, b & 255].join('.') : ''
    }
    return host === '::' ? '' : host
  } catch {
    return ''
  }
}

export function findExitIpConflicts(proxies: BrowserProxy[], profiles: ProfileBinding[], health: HealthMap) {
  const bindings = new Map<string, Map<string, string>>()
  for (const profile of profiles) {
    if (profile.deletedAt) continue
    // 启动时可能临时直连或指定其他节点，运行中不能用保存的绑定推断出口。
    const fixed = !profile.proxyMode || profile.proxyMode === 'fixed'
    const id = profile.running ? profile.activeProxyId : fixed ? profile.proxyId : ''
    const key = id?.trim().toLowerCase()
    if (!key) continue
    const names = bindings.get(key) ?? new Map<string, string>()
    names.set(profile.profileId, profile.profileName || profile.profileId)
    bindings.set(key, names)
  }

  const groups = new Map<string, ExitIpConflict>()
  for (const proxy of proxies) {
    const { proxyId, proxyConfig, proxyName } = proxy
    const record = health[proxyId]
    if (proxyId === '__direct__' || proxyConfig === 'direct://' || !record?.ok) continue
    const ip = canonicalIp(record.ip)
    if (!ip) continue
    const names = bindings.get(proxyId.trim().toLowerCase())
    const group: ExitIpConflict = groups.get(ip) ?? { ip, nodes: [], profileCount: 0 }
    group.nodes.push({ id: proxyId, name: proxyName || proxyId, updatedAt: record.updatedAt, profiles: names ? [...names.values()] : [] })
    group.profileCount += names?.size ?? 0
    groups.set(ip, group)
  }
  const byProxy = new Map<string, ExitIpConflict>()
  for (const [ip, group] of groups) {
    if (group.nodes.length < 2 && group.profileCount < 2) {
      groups.delete(ip)
      continue
    }
    for (const node of group.nodes) byProxy.set(node.id, group)
  }
  return { groups, byProxy }
}
