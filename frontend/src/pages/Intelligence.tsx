import { useEffect, useState } from 'react'
import { api, post } from '../services/api'

type Address = { chain: string; address: string }
type Quota = { configured: boolean; monthly_budget: number; used: number }
type Preview = Address & { quota: Quota; expected_requests: number; approval?: string }
type Result = Address & {
  count: number; screened_at: string
  reports: { id: string; scamCategory?: string; description?: string; createdAt: string; checked: boolean; trusted: boolean }[]
}
const endpoint = '/intelligence/chainabuse'
const chains = ['BTC', 'ETH', 'BASE', 'ARBITRUM', 'POLYGON', 'AVALANCHE', 'BINANCE']

export default function Intelligence({ id, auth }: { id: string; auth: number }) {
  const [chain, setChain] = useState('ETH')
  const [address, setAddress] = useState('')
  const [quota, setQuota] = useState<Quota>()
  const [preview, setPreview] = useState<Preview>()
  const [result, setResult] = useState<Result>()
  const [candidates, setCandidates] = useState<{ items: Address[]; invalid_rows: number }>()
  const [issue, setIssue] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    const request = new AbortController()
    const showError = (error: Error) => { if (!request.signal.aborted) setIssue(error.message) }
    api<Quota>(endpoint + '/quota', { signal: request.signal }).then(setQuota, showError)
    if (id) api<{ items: Address[]; invalid_rows: number }>('/datasets/' + id + '/addresses', { signal: request.signal })
      .then(setCandidates, showError)
    return () => request.abort()
  }, [id, auth])

  function change(value: Address) {
    setChain(value.chain)
    setAddress(value.address)
    setPreview(undefined)
    setResult(undefined)
    setIssue('')
  }

  async function previewRequest() {
    setBusy(true)
    setIssue('')
    setResult(undefined)
    setPreview(undefined)
    try {
      const next = await post<Preview>(endpoint + '/preview', { chain, address })
      setPreview(next)
      setQuota(next.quota)
    } catch (error) { setIssue((error as Error).message) }
    finally { setBusy(false) }
  }

  async function screen() {
    if (!preview?.approval) return
    setBusy(true)
    setIssue('')
    setPreview(undefined)
    try {
      setResult(await post<Result>(endpoint + '/screen', {
        chain: preview.chain, address: preview.address, approval: preview.approval,
      }))
    } catch (error) { setIssue((error as Error).message) }
    finally {
      api<Quota>(endpoint + '/quota').then(setQuota).catch(() => undefined)
      setBusy(false)
    }
  }

  return <>
    <h1>Threat Intelligence</h1>
    <section className="panel dataset-panel">
      <h2>Chainabuse address screening</h2>
      <p>{quota?.configured ? `${quota.used} of ${quota.monthly_budget} requests used in FraudGraph this month.` : 'Chainabuse is unavailable until an API key is configured on the server.'}</p>
      <p className="muted">A public report is an allegation. No reports on file is an inconclusive result.</p>
      <p className="muted">Supported formats are legacy Bitcoin and EVM addresses on the listed chains.</p>
      {issue && <p role="alert">{issue}</p>}
      {candidates && <>
        <label>Address from dataset <select disabled={busy} defaultValue="" onChange={event => {
          if (event.target.value) change(candidates.items[Number(event.target.value) - 1])
        }}><option value="">Select one address</option>{candidates.items.map((item, i) =>
          <option key={item.chain + ':' + item.address} value={i + 1}>{item.chain} · {item.address}</option>)}</select></label>
        <p>{candidates.items.length} unique eligible addresses · {candidates.invalid_rows} invalid or unsupported rows</p>
      </>}
      <form onSubmit={event => { event.preventDefault(); previewRequest() }}>
        <div className="dataset-controls">
          <label>Chain<select disabled={busy} value={chain} onChange={event => change({ chain: event.target.value, address })}>
            {chains.map(value => <option key={value}>{value}</option>)}
          </select></label>
          <label>Public wallet address<input disabled={busy} value={address} maxLength={100}
            onChange={event => change({ chain, address: event.target.value })} /></label>
        </div>
        <button className="button primary" disabled={busy || !address.trim()}>Preview request</button>
      </form>
      {preview && <div>
        <p>{preview.chain} · <span className="mono">{preview.address}</span> · {preview.expected_requests} expected request.</p>
        {preview.approval ? <button className="button" onClick={screen} disabled={busy}>Approve and send to Chainabuse</button>
          : <p>Screening is unavailable with the current connection or quota status.</p>}
      </div>}
    </section>
    {result && <section className="panel dataset-panel">
      <h2>Public reports</h2>
      <p>{result.chain} · <span className="mono">{result.address}</span></p>
      <p>{result.count} reports reported by provider · {result.reports.length} public results shown</p>
      {result.reports.map(report => <details key={report.id}>
        <summary>{report.scamCategory || 'Unspecified category'} · <span className="mono">{report.id}</span></summary>
        <p>{report.createdAt} · Checked {report.checked ? 'yes' : 'no'} · Trusted contributor {report.trusted ? 'yes' : 'no'}</p>
        {report.description && <p>{report.description}</p>}
      </details>)}
    </section>}
  </>
}
