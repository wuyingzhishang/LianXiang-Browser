import { useState } from 'react'
import { ArrowRight, Globe2, Laptop, Loader2, RadioTower } from 'lucide-react'
import { Button, Modal } from '../../../shared/components'
import { browserProxyDiagnoseIP } from '../api'
import { ensureProxySpeedListener } from '../proxySpeedService'
import type { IPPureResult, ProxyIPHealthResult } from '../types'

export const diagnosticHint = '通过当前节点测速并查询 IPPure，同时将出口 IP 交给 IPQuery、IP-API（HTTP）和 ipwho.is 核验'

type Target = { proxyId: string; proxyName: string }
type View = { node: Target; result?: ProxyIPHealthResult; error?: string }

export function useProxyDiagnostic(onResult?: (result: ProxyIPHealthResult) => void) {
  const [view, setView] = useState<View>()
  const [open, setOpen] = useState(false)
  const [pending, setPending] = useState('')

  const inspect = (node: Target, result: ProxyIPHealthResult) => {
    setView({ node, result })
    setOpen(true)
  }

  const run = async (node: Target) => {
    if (pending) return
    const request = { node }
    setView(request)
    setOpen(true)
    setPending(node.proxyId)
    try {
      ensureProxySpeedListener()
      const result = await browserProxyDiagnoseIP(node.proxyId)
      onResult?.(result)
      setView(current => current === request ? { node, result } : current)
    } catch (error) {
      setView(current => current === request ? { node, error: error instanceof Error ? error.message : String(error) } : current)
    } finally {
      setPending('')
    }
  }

  return { run, inspect, pending, modal: view && (
    <Modal open={open} onClose={() => setOpen(false)} title="代理检测详情" width="610px"
      footer={<>
        <Button variant="secondary" onClick={() => setOpen(false)}>关闭</Button>
        <Button title={diagnosticHint} loading={pending === view.node.proxyId} disabled={!!pending} onClick={() => void run(view.node)}>
          {view.result?.diagnostic ? '重新检测' : '测速查 IP'}
        </Button>
      </>}>
      <div className="space-y-4 text-sm text-[var(--color-text-primary)]">
        <div className="break-all font-medium">{view.node.proxyName || view.node.proxyId}</div>
        {view.error ? <p role="alert" className="break-all text-[var(--color-error)]">{view.error}</p>
          : view.result ? <Report key={view.result.updatedAt} result={view.result} />
          : <div role="status" className="flex items-center gap-2 py-4"><Loader2 className="size-4 animate-spin" />正在测速并查询出口 IP…</div>}
        <p className="text-xs leading-5 text-[var(--color-text-secondary)]">{diagnosticHint}。评分仅供参考。</p>
      </div>
    </Modal>
  ) }
}

function singleIPPure(result: ProxyIPHealthResult): IPPureResult | undefined {
  const raw = result.rawData
  if (!result.ok || result.diagnostic || raw?._targetUrl !== 'https://my.ippure.com/v1/info') return
  return {
    error: '',
    fraudScore: raw.fraudScore != null && !result.ip.includes(':') && result.fraudScore >= 0 && result.fraudScore <= 100 ? result.fraudScore : null,
    isResidential: typeof raw.isResidential === 'boolean' ? raw.isResidential : null,
    isBroadcast: typeof raw.isBroadcast === 'boolean' ? raw.isBroadcast : null,
    asn: Number(String(raw.asn ?? '').replace(/^AS/i, '')) || 0,
    asOrganization: result.asOrganization,
    country: result.country,
    countryCode: String(raw.countryCode || ''),
    region: result.region,
    city: result.city,
  }
}

export function healthSummary(result: ProxyIPHealthResult) {
  const d = result.diagnostic
  if (d) {
    const risk = d.ippure?.error ? null : d.ippure?.fraudScore
    return [d.score == null ? '' : `纯净度 ${d.score}`, risk == null ? '' : `IPPure 风险 ${risk}`].filter(Boolean).join(' · ') || '暂无评分'
  }
  const pure = singleIPPure(result)
  if (pure) return pure.fraudScore == null ? 'IPPure 风险未知' : `IPPure 风险 ${pure.fraudScore}`
  const raw = result.rawData || {}
  return [raw.fraudScore != null ? `欺诈风险 ${result.fraudScore}` : '',
    raw.isResidential != null ? (result.isResidential ? '住宅' : '非住宅') : ''].filter(Boolean).join(' · ')
}

function IPPureSummary({ info }: { info: IPPureResult }) {
  if (info.error) {
    return <p role="status" className="break-words border-t border-[var(--color-border)] pt-3 text-xs">
      <strong>IPPure</strong> · {info.error}
    </p>
  }
  const location = [info.country || info.countryCode, info.region, info.city].filter(Boolean).join(' · ')
  const network = [info.asn ? `AS${info.asn}` : '', info.asOrganization].filter(Boolean).join(' · ')
  return <section aria-label="IPPure 检测结果" className="space-y-1.5 border-t border-[var(--color-border)] pt-3 text-xs">
    <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
      <h4 className="text-sm font-semibold">IPPure</h4>
      <span>欺诈风险 <strong className="tabular-nums">{info.fraudScore ?? '未知'}</strong>（越低越好）</span>
      <span>{info.isResidential == null ? '住宅属性未知' : info.isResidential ? '住宅 IP' : '非住宅 IP'}</span>
      <span>{info.isBroadcast == null ? '广播属性未知' : info.isBroadcast ? '广播 IP' : '非广播 IP'}</span>
    </div>
    {(location || network) && <div className="break-words text-[var(--color-text-secondary)]">
      {[location, network].filter(Boolean).join(' / ')}
    </div>}
  </section>
}

function Report({ result }: { result: ProxyIPHealthResult }) {
  const d = result.diagnostic
  const pure = d?.ippure ?? singleIPPure(result)
  const score = d?.score
  const level = score == null ? '数据不足' : score >= 90 ? '极低风险' : score >= 70 ? '低风险' : score >= 40 ? '中等风险' : '高风险'
  const color = score == null ? 'var(--color-border)' : score >= 70 ? 'var(--color-success)' : score >= 40 ? 'var(--color-warning)' : 'var(--color-error)'
  const location = [result.country, result.region, result.city].filter(Boolean).join(' · ')
  const type = d?.mobile ? '移动网络' : d?.hosting ? '数据中心' : pure?.isResidential || result.isResidential ? '住宅网络' : ''
  const flags = [
    ['代理 / VPN', d?.proxyVpn], ['Tor 节点', d?.tor], ['机房托管', d?.hosting],
  ] as const
  return <>
    {d && <div className="grid grid-cols-[1fr_auto_1.5fr_auto_1fr] items-start gap-1 rounded-xl bg-[var(--color-bg-muted)] p-3 text-center text-xs">
      <div><Laptop className="mx-auto mb-2 size-5" />本机</div>
      <ArrowRight className="size-4 mt-1 opacity-50" aria-hidden />
      <div className="break-all"><Globe2 className="mx-auto mb-2 size-5" />落地节点 · {d.engine}
        <div className="mt-1 text-[var(--color-text-secondary)]">{location}</div>
      </div>
      <ArrowRight className="size-4 mt-1 opacity-50" aria-hidden />
      <div className="break-all"><RadioTower className="mx-auto mb-2 size-5" />{d.target || '测速目标'}
        <div className="mt-1 font-semibold">{d.speedError ? '测速失败' : `${d.latencyMs} ms`}</div>
      </div>
    </div>}
    {d?.speedError && <p className="break-all text-xs text-[var(--color-error)]">测速失败 · {d.speedError}</p>}
    {!result.ok ? <p role="alert" className="break-all text-[var(--color-error)]">{result.error || '未获取到出口 IP'}</p>
      : <div className="space-y-3">
        <div className="flex items-center gap-4">
          {d && <div className="grid size-[72px] shrink-0 place-items-center rounded-full" aria-label="IP 纯净度"
            style={{ background: `conic-gradient(${color} ${score ?? 0}%, var(--color-border) 0)` }}>
            <div className="flex size-[62px] flex-col items-center justify-center rounded-full bg-[var(--color-bg-elevated)]">
              <strong className="text-xl leading-6">{score ?? '—'}</strong><span className="text-[11px]">纯净度</span>
            </div>
          </div>}
          <div className="min-w-0 space-y-1">
            <div className="break-all font-mono text-base font-semibold">{result.ip || '未返回 IP'}</div>
            <div className="text-xs font-medium">
              {d ? [level, type, d.broadcast == null ? '' : d.broadcast ? '疑似广播 IP' : '原生 IP'].filter(Boolean).join(' · ')
                : pure ? '' : [healthSummary(result), location].filter(Boolean).join(' · ')}
            </div>
            {(d || !pure) && <div className="break-words text-xs text-[var(--color-text-secondary)]">{[d?.asn, d?.org || result.asOrganization].filter(Boolean).join(' · ')}</div>}
          </div>
        </div>
        {d && <>
          <div className="flex flex-wrap gap-2 text-xs">
            {flags.map(([label, flag]) => <span key={label} className="inline-flex items-center gap-1.5 rounded-md bg-[var(--color-bg-muted)] px-2 py-1">
              <span aria-hidden className="size-1.5 rounded-full" style={{ background: flag == null ? 'var(--color-text-muted)' : flag ? 'var(--color-warning)' : 'var(--color-success)' }} />
              {label} {flag == null ? '未知' : flag ? '命中' : '未命中'}
            </span>)}
            <span className="rounded-md bg-[var(--color-bg-muted)] px-2 py-1">IPQuery 欺诈风险 {d.fraud == null ? '未知' : `${d.fraud}/100`}</span>
          </div>
          <div className="text-xs text-[var(--color-text-secondary)]">
            {d.sources.length > 1 ? `${d.sources.length} 源交叉验证` : d.sources.length ? '仅 1 源返回' : '风险源均未返回有效数据'}
            {d.sources.length > 0 && ' · ' + d.sources.join(' / ')}
          </div>
        </>}
      </div>}
    {pure && <IPPureSummary info={pure} />}
    <details className="border-t border-[var(--color-border)] pt-3 text-xs text-[var(--color-text-secondary)]">
      <summary className="cursor-pointer">检测数据 · {result.source} · {new Date(result.updatedAt).toLocaleString()}</summary>
      {d && <p className="mt-2 leading-5">纯净度越高越好。IPQuery 和 IPPure 的风险分取较高值，再结合代理、Tor、机房及广播标记计算。仅统计与当前出口 IP 一致且返回有效信息的服务。</p>}
      <pre className="mt-2 max-h-60 overflow-auto rounded-lg bg-[var(--color-bg-muted)] p-3 leading-5">{JSON.stringify({ rawData: result.rawData, diagnostic: d }, null, 2)}</pre>
    </details>
  </>
}
