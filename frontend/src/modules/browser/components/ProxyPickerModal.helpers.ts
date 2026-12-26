import { buildChainImportCandidate, parseChainSocks5Config } from '../pages/proxyPool/helpers.chain.ts'
import { CHAIN_SOCKS5_PREFIX, type ChainImportForm as ChainEditForm } from '../pages/proxyPool/helpers.types.ts'
export { listChainSelectableProxies, parseChainSocks5Config, toChainEditForm, withChainHopFieldChanged, withChainHopProxyPicked } from '../pages/proxyPool/helpers.chain.ts'
export type { ChainImportForm as ChainEditForm, ChainHopForm } from '../pages/proxyPool/helpers.types.ts'

export type SpeedResult = { ok: boolean; latencyMs: number; engine?: string; error: string; testedAt?: string; fingerprint?: string }

export const INITIAL_CHAIN_EDIT_FORM: ChainEditForm = {
  proxyName: '',
  localPort: '',
  first: { protocol: 'http', server: '', port: '', username: '', password: '' },
  second: { protocol: 'http', server: '', port: '', username: '', password: '' },
}

export const ALL_GROUP = '__all__'
export const DIRECT_PROXY_ID = '__direct__'
export const SPEED_RESULT_EVENT = 'proxy:speed:result'
export const BATCH_TEST_CONCURRENCY = 20

export function buildChainProxyConfig(form: ChainEditForm): string {
  return buildChainImportCandidate(form).proxyConfig
}

export function formatProxyConfigForDisplay(proxyConfig: string): string {
  const raw = (proxyConfig || '').trim()
  if (!raw.toLowerCase().startsWith(CHAIN_SOCKS5_PREFIX)) return raw
  return parseChainSocks5Config(raw)?.hops?.map(hop => hop.server).join(' → ') || '链式代理配置无效'
}
