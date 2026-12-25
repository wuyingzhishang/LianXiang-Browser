import type { ChainHopForm, ChainImportForm, ChainSocks5Config, ChainSocks5HopConfig, ImportCandidate } from './helpers.types.ts'
import { CHAIN_SOCKS5_PREFIX } from './helpers.types.ts'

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
      return { protocol, server, port, node }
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

  return {
    protocol,
    server,
    port: portValue,
    username: username || undefined,
    password: password || undefined,
    node,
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
