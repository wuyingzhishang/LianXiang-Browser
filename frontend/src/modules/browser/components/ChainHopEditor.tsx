import { FormItem, Input, Select } from '../../../shared/components'
import type { BrowserProxy } from '../types'
import type { ChainHopForm } from '../pages/proxyPool/helpers.types'
import { parseProxyInfo } from '../pages/proxyPool/helpers.clash'

interface ChainHopEditorProps {
  title: string
  hop: ChainHopForm
  proxyOptions: BrowserProxy[]
  onChange: (field: keyof ChainHopForm, value: string) => void
  onPickProxy: (proxyId: string) => void
}

function proxyOptionLabel(proxy: BrowserProxy): string {
  const info = parseProxyInfo(proxy.proxyConfig || '')
  const server = info.server && info.server !== '-' ? ` · ${info.server}:${info.port || '-'}` : ''
  return `${proxy.proxyName || proxy.proxyId}（${info.type || '-'}${server}）`
}

/** 链式代理单跳编辑：可直接从代理池选择已有节点（类似 Clash 的 dialer-proxy），也可手动填写。 */
export function ChainHopEditor({ title, hop, proxyOptions, onChange, onPickProxy }: ChainHopEditorProps) {
  const refProxyId = hop.proxyRef?.proxyId || ''
  const refMissing = !!hop.proxyRef && !proxyOptions.some(proxy => (proxy.proxyId || '').trim() === refProxyId)
  const proxySelectOptions = [
    { value: '', label: '手动填写' },
    ...proxyOptions.map(proxy => ({ value: proxy.proxyId, label: proxyOptionLabel(proxy) })),
    ...(refMissing && hop.proxyRef
      ? [{ value: hop.proxyRef.proxyId, label: `${hop.proxyRef.proxyName}（不在可选列表）` }]
      : []),
  ]

  return (
    <div className="rounded-md border border-[var(--color-border)] p-3 space-y-3">
      <h4 className="text-sm font-medium text-[var(--color-text-primary)]">{title}</h4>
      <FormItem label="从代理池选择（可选）" hint={hop.proxyRef
        ? `已引用「${hop.proxyRef.proxyName}」选择时的配置快照；修改下方任一字段后转为手动配置。`
        : '直接选用池中已有节点作为这一跳，无需重复填写地址和凭据。'}>
        <Select
          value={refProxyId}
          onChange={e => onPickProxy(e.target.value)}
          options={proxySelectOptions}
        />
      </FormItem>
      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
        <FormItem label="协议">
          <Select
            value={hop.protocol}
            onChange={e => onChange('protocol', e.target.value)}
            disabled={!!hop.node}
            options={hop.node ? [{ value: hop.protocol, label: hop.protocol.toUpperCase() }] : [
              { value: 'http', label: 'HTTP' },
              { value: 'https', label: 'HTTPS' },
              { value: 'socks5', label: 'SOCKS5' },
            ]}
          />
        </FormItem>
        <FormItem label="代理地址" required>
          <Input value={hop.server} onChange={e => onChange('server', e.target.value)} placeholder="代理地址" />
        </FormItem>
        <FormItem label="代理端口" required>
          <Input type="number" min={1} max={65535} value={hop.port} onChange={e => onChange('port', e.target.value)} placeholder="端口" />
        </FormItem>
        <FormItem label="账号（可选）">
          <Input disabled={!!hop.node} value={hop.username} onChange={e => onChange('username', e.target.value)} />
        </FormItem>
        <FormItem label={hop.node ? (['vmess', 'vless'].includes(hop.protocol) ? 'UUID' : '密码') : '密码（可选）'}>
          <Input type="password" value={hop.password} onChange={e => onChange('password', e.target.value)} />
        </FormItem>
      </div>
    </div>
  )
}
