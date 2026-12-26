import yaml from 'js-yaml'
import type { BrowserProxy } from '../../types'
import type { ChainHopForm, ChainImportForm, ChainProxyRef, ChainSocks5Config, ChainSocks5HopConfig, ClashProxy, ImportCandidate } from './helpers.types.ts'
import { CHAIN_SOCKS5_PREFIX } from './helpers.types.ts'

const CHAIN_HOP_NODE_TYPES = new Set(['vmess', 'vless', 'trojan', 'ss'])

function cloneChainNode<T>(value: T): T {
  return JSON.parse(JSON.stringify(value)) as T
}

function parseChainProxyRef(raw: unknown): ChainProxyRef | undefined {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return undefined
  const record = raw as Record<string, unknown>
  const proxyId = String(record.proxyId ?? '').trim()
  if (!proxyId) return undefined
  return {
    proxyId,
    proxyName: String(record.proxyName ?? '').trim() || proxyId,
  }
}

function parseChainPlainProxy(raw: string): { protocol: string; server: string; port: number; username: string; password: string } | null {
  const match = raw.match(/^(https?|socks5h?|socks):\/\//i)
  if (!match) return null
  let protocol = match[1].toLowerCase()
  if (protocol === 'socks' || protocol === 'socks5h') protocol = 'socks5'
  try {
    const parsed = new URL(raw)
    const server = parsed.hostname.replace(/^\[(.*)\]$/, '$1').trim()
    // URL 会吞掉协议默认端口（https://host 的 443），这里补回默认值
    const defaultPort = protocol === 'https' ? '443' : protocol === 'http' ? '80' : ''
    const port = Number(parsed.port || defaultPort)
    if (!server || !Number.isInteger(port) || port < 1 || port > 65535) return null
    return {
      protocol,
      server,
      port,
      username: parsed.username ? decodeURIComponent(parsed.username) : '',
      password: parsed.password ? decodeURIComponent(parsed.password) : '',
    }
  } catch {
    return null
  }
}

function parseChainClashNode(raw: string): ClashProxy | null {
  let parsed: unknown
  try {
    parsed = yaml.load(raw)
  } catch {
    return null
  }
  const candidate = Array.isArray(parsed) ? parsed[0] : parsed
  if (!candidate || typeof candidate !== 'object') return null
  const record = candidate as Record<string, unknown>
  const type = String(record.type ?? '').trim().toLowerCase()
  if (!CHAIN_HOP_NODE_TYPES.has(type)) return null
  const server = String(record.server ?? '').trim()
  const port = Number(record.port)
  if (!server || !Number.isInteger(port) || port < 1 || port > 65535) return null
  if (String(record['dialer-proxy'] ?? '').trim()) return null
  if (type === 'vmess' || type === 'vless') {
    if (!String(record.uuid ?? '').trim()) return null
  } else {
    if (!String(record.password ?? '').trim()) return null
    if (type === 'ss' && (!String(record.cipher ?? '').trim() || String(record.plugin ?? '').trim())) return null
  }
  return { ...record, type, server, port } as ClashProxy
}

function isPlainHopCredentialsUsable(plain: { username: string; password: string }): boolean {
  return !plain.password || !!plain.username
}

/** 判断池内代理能否直接作为链式代理的一跳（与后端链式校验规则保持一致）。 */
export function isChainSelectableProxyConfig(proxyConfig: string): boolean {
  const raw = (proxyConfig || '').trim()
  if (!raw) return false
  const lower = raw.toLowerCase()
  if (lower === 'direct://' || lower.startsWith('virtual://')) return false
  if (parseChainSocks5Config(raw)) return false
  const plain = parseChainPlainProxy(raw)
  if (plain) return isPlainHopCredentialsUsable(plain)
  return !!parseChainClashNode(raw)
}

/** 列出可被链式代理直接选用的代理池节点（排除直连、虚拟分组、链式代理与暂不支持的协议）。 */
export function listChainSelectableProxies(proxies: BrowserProxy[], excludeProxyId?: string): BrowserProxy[] {
  const excluded = (excludeProxyId || '').trim()
  return (proxies || []).filter(proxy => {
    const id = (proxy.proxyId || '').trim()
    if (!id || id === excluded || id === '__direct__' || id.startsWith('__virtual__:')) return false
    return isChainSelectableProxyConfig(proxy.proxyConfig || '')
  })
}

/** 把代理池中的已有代理转换为链式代理某一跳的表单（等价于 Clash 的 dialer-proxy 直接选择）。 */
export function chainHopFormFromProxy(proxy: BrowserProxy): ChainHopForm {
  const raw = (proxy.proxyConfig || '').trim()
  const proxyId = (proxy.proxyId || '').trim()
  const proxyRef: ChainProxyRef = {
    proxyId,
    proxyName: (proxy.proxyName || '').trim() || proxyId,
  }
  const lower = raw.toLowerCase()
  if (!raw || lower === 'direct://' || lower.startsWith('virtual://')) {
    throw new Error('直连或虚拟节点不能作为链式代理的一跳')
  }
  if (parseChainSocks5Config(raw)) {
    throw new Error('链式代理不能嵌套为另一条链式代理的一跳')
  }
  const plain = parseChainPlainProxy(raw)
  if (plain) {
    if (!isPlainHopCredentialsUsable(plain)) {
      throw new Error('该代理只填写了密码没有账号，无法直接作为链式代理的一跳')
    }
    return { ...plain, port: String(plain.port), proxyRef }
  }
  const node = parseChainClashNode(raw)
  if (!node) {
    throw new Error('该代理暂不支持作为链式代理的一跳，请手动填写')
  }
  return {
    protocol: node.type,
    server: node.server,
    port: String(node.port),
    username: String(node.username ?? ''),
    password: node.type === 'ss' || node.type === 'trojan' ? String(node.password ?? '') : String(node.uuid ?? ''),
    node: cloneChainNode(node),
    proxyRef,
  }
}

/** 手动修改某一跳字段后视为手动配置，脱离对代理池节点的引用。 */
export function withChainHopFieldChanged(
  form: ChainImportForm,
  hop: 'first' | 'second',
  field: keyof ChainHopForm,
  value: string,
): ChainImportForm {
  const nextHop: ChainHopForm = { ...form[hop], [field]: value }
  delete nextHop.proxyRef
  return { ...form, [hop]: nextHop }
}

/** 从代理池选择/清除某一跳；传入空 proxyId 仅清除引用，保留当前已填写的字段。 */
export function withChainHopProxyPicked(
  form: ChainImportForm,
  hop: 'first' | 'second',
  proxyId: string,
  proxies: BrowserProxy[],
  excludeProxyId?: string,
): ChainImportForm {
  const id = (proxyId || '').trim()
  if (!id) {
    const nextHop: ChainHopForm = { ...form[hop] }
    delete nextHop.proxyRef
    return { ...form, [hop]: nextHop }
  }
  const excluded = (excludeProxyId || '').trim()
  if (excluded && id === excluded) {
    throw new Error('不能把当前正在编辑的代理选为自己的前置节点')
  }
  const proxy = (proxies || []).find(item => (item.proxyId || '').trim() === id)
  if (!proxy) {
    throw new Error('未找到所选代理，可能已被删除')
  }
  return { ...form, [hop]: chainHopFormFromProxy(proxy) }
}

export function parseChainSocks5Config(proxyConfig: string): ChainSocks5Config | null {
  const cfg = proxyConfig.trim()
  if (!cfg.toLowerCase().startsWith(CHAIN_SOCKS5_PREFIX)) {
    return null
  }

  const encoded = cfg.slice(CHAIN_SOCKS5_PREFIX.length)
  if (!encoded) {
    return null
  }

  try {
    return parsePayload(decodeURIComponent(encoded.replace(/\+/g, ' ')))
  } catch {
    return null
  }
}

export function toChainImportForm(proxyName: string, proxyConfig: string): ChainImportForm | null {
  const cfg = parseChainSocks5Config(proxyConfig)
  return cfg ? toChainEditForm(proxyName, cfg) : null
}

export function toChainEditForm(proxyName: string, cfg: ChainSocks5Config): ChainImportForm {
  const toFormHop = (hop: ChainSocks5HopConfig): ChainHopForm => ({
    protocol: hop.protocol,
    server: hop.server,
    port: String(hop.port),
    username: hop.username || '',
    password: hop.node ? String(hop.protocol === 'ss' || hop.protocol === 'trojan' ? hop.node.password : hop.node.uuid) : hop.password || '',
    node: hop.node,
    ...(hop.proxyRef ? { proxyRef: { ...hop.proxyRef } } : {}),
  })
  return {
    proxyName,
    localPort: cfg.localPort ? String(cfg.localPort) : '',
    first: toFormHop(cfg.first),
    second: toFormHop(cfg.second),
    hops: cfg.hops?.map(toFormHop),
  }
}


export function buildChainImportCandidate(form: ChainImportForm): ImportCandidate {
  const parseHop = (label: string, hop: ChainHopForm): ChainSocks5HopConfig => {
    const protocol = hop.protocol.trim().toLowerCase()
    const proxyRef = parseChainProxyRef(hop.proxyRef)
    if (!hop.node && !['http', 'https', 'socks5'].includes(protocol)) {
      throw new Error(label + '代理协议无效')
    }
    const server = hop.server.trim()
    if (!server) {
      throw new Error(`请输入${label}代理地址`)
    }
    if (/^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//.test(server)) {
      throw new Error(`${label}代理地址只需要填写主机名或 IP，不需要协议头`)
    }

    const portInput = hop.port.trim()
    if (!portInput) {
      throw new Error(`请输入${label}代理端口`)
    }
    if (!/^\d+$/.test(portInput)) {
      throw new Error(`${label}代理端口必须为数字`)
    }

    const port = Number(portInput)
    if (!Number.isInteger(port) || port < 1 || port > 65535) {
      throw new Error(`${label}代理端口必须在 1-65535 之间`)
    }

    if (hop.node) {
      const node: NonNullable<ChainSocks5HopConfig['node']> = { ...hop.node, server, port }
      if (protocol !== node.type) throw new Error(label + '不能直接更改 Clash 节点协议')
      if (protocol === 'ss' || protocol === 'trojan') node.password = hop.password
      else node.uuid = hop.password
      validateNode(node, label)
      return { protocol, server, port, node, ...(proxyRef ? { proxyRef } : {}) }
    }

    const username = hop.username.trim()
    const password = hop.password
    if (password && !username) {
      throw new Error(`${label}填写密码时请同时填写账号`)
    }

    return {
      protocol,
      server,
      port,
      username: username || undefined,
      password: password || undefined,
      ...(proxyRef ? { proxyRef } : {}),
    }
  }

  const localPortInput = form.localPort.trim()
  if (localPortInput && !/^\d+$/.test(localPortInput)) {
    throw new Error('本地监听端口必须为数字')
  }
  const localPort = localPortInput ? Number(localPortInput) : 0
  if (localPortInput && (!Number.isInteger(localPort) || localPort < 1 || localPort > 65535)) {
    throw new Error('本地监听端口必须在 1-65535 之间')
  }

  const configuredHops = [form.first, form.second, ...(form.hops?.slice(2) ?? [])]
  const hops = configuredHops.map((hop, index) => parseHop(`第 ${index + 1} 跳`, hop))
  const payload = {
    hops,
    localPort: localPort > 0 ? localPort : undefined,
  }

  return {
    proxyName: form.proxyName.trim() || `链式代理-${hops[0].server}-${hops[hops.length - 1].server}`,
    proxyConfig: `${CHAIN_SOCKS5_PREFIX}${encodeURIComponent(JSON.stringify(payload))}`,
  }
}

function parseOptionalChainPort(raw: unknown, label: string): number | undefined {
  if (raw === undefined || raw === null || String(raw).trim() === '') {
    return undefined
  }
  const value = Number(raw)
  if (!Number.isInteger(value) || value < 1 || value > 65535) {
    throw new Error(`${label}必须在 1-65535 之间`)
  }
  return value
}

function validateNode(node: NonNullable<ChainSocks5HopConfig['node']>, label: string) {
  if (node['dialer-proxy']) throw new Error(label + '不能再引用前置代理')
  if (node.type === 'vmess' || node.type === 'vless') {
    if (!String(node.uuid ?? '').trim()) throw new Error(label + '缺少 UUID')
  } else if (node.type === 'ss' || node.type === 'trojan') {
    if (!String(node.password ?? '').trim()) throw new Error(label + '缺少密码')
    if (node.type === 'ss' && (!node.cipher || node.plugin)) throw new Error(label + '需要指定加密方式且不带插件的 SS 节点')
  } else {
    throw new Error(label + '不支持该 Clash 节点类型')
  }
}

function parseChainQuickImportHop(raw: unknown, label: string): ChainSocks5HopConfig {
  if (!raw || typeof raw !== 'object') {
    throw new Error(`${label}缺少配置`)
  }

  const hop = raw as Record<string, unknown>
  const node = hop.node as ChainSocks5HopConfig['node']
  if (node != null && typeof node !== 'object') throw new Error(label + '节点格式无效')
  let protocol = String(node ? node.type : hop.protocol || 'socks5').trim().toLowerCase()
  if (node) {
    node.type = protocol
    validateNode(node, label)
  } else if (hop.tls && protocol === 'http') {
    protocol = 'https'
  } else if (hop.tls && protocol === 'socks5') {
    throw new Error(label + '不支持 SOCKS5 over TLS')
  }
  if (!node && protocol !== 'socks5' && protocol !== 'http' && protocol !== 'https') {
    throw new Error(`${label}仅支持 http / https / socks5，或传入 node`)
  }

  const server = String((node ?? hop).server || '').trim()
  if (!server) {
    throw new Error(`${label}缺少 server`)
  }

  const portValue = Number((node ?? hop).port)
  if (!Number.isInteger(portValue) || portValue < 1 || portValue > 65535) {
    throw new Error(`${label}缺少有效 port`)
  }

  const username = String(hop.username || '').trim()
  const password = hop.password === undefined || hop.password === null ? '' : String(hop.password)
  if (password && !username) {
    throw new Error(`${label}填写 password 时请同时填写 username`)
  }

  const proxyRef = parseChainProxyRef(hop.proxyRef)
  return {
    protocol,
    server,
    port: portValue,
    username: username || undefined,
    password: password || undefined,
    node,
    ...(proxyRef ? { proxyRef } : {}),
  }
}

function parsePayload(raw: string) {
  const text = raw.trim()
  if (!text) {
    throw new Error('请输入链式代理 JSON')
  }

  let payload: Record<string, unknown>
  try {
    payload = JSON.parse(text) as Record<string, unknown>
  } catch {
    throw new Error('JSON 格式无效')
  }

  if (!payload || typeof payload !== 'object' || Array.isArray(payload)) {
    throw new Error('JSON 根节点必须是对象')
  }

  if ('hops' in payload && !Array.isArray(payload.hops)) throw new Error('hops 必须为数组')
  if (Array.isArray(payload.hops) && ('first' in payload || 'second' in payload)) {
    throw new Error('链式代理不能同时指定 hops 和 first/second')
  }
  const rawHops = Array.isArray(payload.hops) ? payload.hops : [payload.first, payload.second]
  if (rawHops.length < 2) throw new Error('链式代理至少需要两跳')
  const parsedHops = rawHops.map((hop, index) => parseChainQuickImportHop(hop, `第 ${index + 1} 跳`))
  const first = parsedHops[0]
  const second = parsedHops[1]
  const localPort = payload.localPort === 0 ? undefined : parseOptionalChainPort(payload.localPort, 'localPort')
  const proxyName = String(payload.name ?? payload.proxyName ?? '').trim()
  const groupName = String(payload.group ?? payload.groupName ?? '').trim()

  return { first, second, hops: parsedHops, localPort, proxyName, groupName }
}

export function parseChainImportJSON(raw: string): { form: ChainImportForm; groupName: string } {
  const cfg = parsePayload(raw)
  return { form: toChainEditForm(cfg.proxyName, cfg), groupName: cfg.groupName }
}
