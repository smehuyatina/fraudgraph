import { useCallback, useEffect, useRef, useState } from 'react'
import { APIError, api, post } from '../services/api'
import Elliptic2Neighborhood from './Elliptic2Neighborhood'

type DatasetFile = { name: string; size: number; offset: number }
type Dataset = { id: string; name: string; files: DatasetFile[]; sha256?: string; duplicate_of?: string }
type Sample = { name: string; header?: string[]; rows?: string[][]; warning?: string }
type AvailableModel = { id: string; version: string; dataset_type: string; edge_source?: string; training_labels: number; quality?: { inference_allowed: boolean; reasons: string[] } }
type Preview = { type: string; status: string; missing?: string[]; files: Sample[] }

const chunkSize = 4 * 1024 * 1024
const bankFields = ['id', 'sender', 'receiver', 'amount_minor', 'currency', 'timestamp', 'type',
  'source_country', 'destination_country', 'device_id', 'status']
const uploadKey = 'fg-dataset-upload'
const size = (bytes: number) => new Intl.NumberFormat('en', {
  style: 'unit', unit: 'megabyte', maximumFractionDigits: 2
}).format(bytes / 1_000_000)

function fingerprint(files: File[]) {
  return JSON.stringify(files.map(file => [file.name, file.size, file.lastModified]))
}
function savedUpload(): { id: string; fingerprint: string } | undefined {
  try {
    return JSON.parse(sessionStorage.getItem(uploadKey) ?? 'null') ?? undefined
  } catch {
    return undefined
  }
}

export default function Datasets({ library, auth, banking, blockchain, initialCluster, lookupQuery }: {
  library: boolean; auth: number; banking: boolean; blockchain: boolean; initialCluster: string; lookupQuery: string
}) {
  const [items, setItems] = useState<Dataset[]>([])
  const [files, setFiles] = useState<File[]>([])
  const [name, setName] = useState('')
  const [notice, setNotice] = useState('')
  const [issue, setIssue] = useState('')
  const [busy, setBusy] = useState(false)
  const [progress, setProgress] = useState(0)
  const [preview, setPreview] = useState<Preview>()
  const [previewID, setPreviewID] = useState('')
  const [researchSample, setResearchSample] = useState(8)
  const [trainingSample, setTrainingSample] = useState(256)
  const [researchSeed, setResearchSeed] = useState(42)
  const [component, setComponent] = useState('')
  const [model, setModel] = useState('')
  const [models, setModels] = useState<AvailableModel[]>([])
  const selectedModel = models.find(item => item.id === model)
  const upload = useRef<AbortController>(null)
  const directory = useRef<HTMLInputElement>(null)

  const refresh = useCallback(async (signal?: AbortSignal) => {
    const result = await api<{ items: Dataset[] }>('/datasets?limit=128', { signal })
    setItems(result.items)
  }, [])
  useEffect(() => {
    const request = new AbortController()
    setIssue('')
    refresh(request.signal).catch(error => {
      if (!request.signal.aborted) setIssue(error.message)
    })
    return () => {
      request.abort()
      upload.current?.abort()
    }
  }, [refresh, auth])
  useEffect(() => { directory.current?.setAttribute('webkitdirectory', '') }, [library])

  useEffect(() => {
    if (preview?.type !== 'elliptic1' && preview?.type !== 'elliptic2') return
    const request = new AbortController()
    const edgeSource = preview.files.some(file => file.name.split('/').at(-1)?.toLowerCase() === 'background_edges.csv')
      ? 'background_edges.csv' : 'edges.csv'
    api<{ items: AvailableModel[] }>('/models?limit=128', { signal: request.signal }).then(result =>
      setModels(result.items.filter(item => item.dataset_type === preview.type &&
        (preview.type !== 'elliptic2' || item.edge_source === edgeSource))),
      error => { if (!request.signal.aborted) setIssue(error.message) })
    return () => request.abort()
  }, [preview])

  function select(selected: File[]) {
    setProgress(0)
    setFiles(selected)
    setIssue('')
    setNotice('')
    setPreview(undefined)
    if (selected.length) {
      setName(selected[0].webkitRelativePath.split('/')[0] || selected[0].name)
    }
  }

  async function start() {
    if (!files.length || upload.current) return
    const request = new AbortController()
    upload.current = request
    setBusy(true)
    setIssue('')
    setNotice('')
    setProgress(0)
    setPreview(undefined)
    const signal = request.signal
    const signature = fingerprint(files)
    const saved = savedUpload()
    const total = files.reduce((sum, file) => sum + file.size, 0)
    const update = (item: Dataset) => setProgress(item.files.reduce((sum, file) => sum + file.offset, 0))
    try {
      let item: Dataset | undefined
      if (saved?.fingerprint === signature) {
        try {
          item = await api<Dataset>('/datasets/' + saved.id, { signal })
        } catch (error) {
          if (!(error instanceof APIError) || error.status !== 404) throw error
        }
      }
      if (!item) {
        item = await api<Dataset>('/datasets/upload', {
          method: 'POST', signal, headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ name, files: files.map(file => ({ name: file.name, size: file.size })) }),
        })
        sessionStorage.setItem(uploadKey, JSON.stringify({ id: item.id, fingerprint: signature }))
      }
      update(item)
      for (const [index, source] of files.entries()) {
        while (item.files[index].offset < source.size) {
          const offset: number = item.files[index].offset
          const chunk = source.slice(offset, Math.min(source.size, offset + chunkSize))
          item = await api<Dataset>('/datasets/' + item.id + '/files/' + index, {
            method: 'PUT', signal, headers: { 'Upload-Offset': String(offset), 'Content-Type': 'application/octet-stream' }, body: chunk,
          })
          update(item)
        }
      }
      setProgress(total)
      setNotice('Checking file signatures and samples…')
      const result = await api<Preview>('/datasets/' + item.id + '/validate', { method: 'POST', signal })
      sessionStorage.removeItem(uploadKey)
      setPreview(result)
      setPreviewID(item.id)
      setNotice('Upload complete.')
      await refresh(signal)
    } catch (error) {
      const message = error instanceof Error ? error.message : 'Upload failed'
      if (signal.aborted) setNotice('Upload paused. Select the same files to resume.')
      else { setIssue(message); setNotice('') }
      refresh().catch(() => undefined)
    } finally {
      upload.current = null
      setBusy(false)
    }
  }

  async function inspect(item: Dataset) {
    setIssue('')
    setPreview(undefined)
    try {
      const path = '/datasets/' + item.id
      const result = item.sha256 ? await api<Preview>(path + '/preview') : await post<Preview>(path + '/validate')
      setPreview(result)
      setPreviewID(item.id)
      await refresh()
    } catch (error) { setIssue((error as Error).message) }
  }

  async function scan(id: string, profile = 'quick', mapping?: { file: string; columns: Record<string, string> }) {
    setIssue('')
    try {
      const job = await post<{ id: string }>('/scans', {
        dataset_id: id, profile, ...(profile.endsWith('_infer') ? { model_id: model } : {}), ...(mapping ? { banking: mapping } : {}), ...(profile.startsWith('elliptic2_')
          ? { research: { sample: profile === 'elliptic2_train' ? trainingSample : researchSample,
            seed: researchSeed, component: profile === 'elliptic2_train' ? '' : component.trim() } } : {}),
      })
      location.hash = 'scan-history/' + job.id
    } catch (error) { setIssue((error as Error).message) }
  }

  async function remove(item: Dataset) {
    if (!window.confirm('Delete the stored files for ' + item.name + '?')) return
    try {
      await api('/datasets/' + item.id, { method: 'DELETE' })
      if (savedUpload()?.id === item.id) sessionStorage.removeItem(uploadKey)
      setPreview(undefined)
      setIssue('')
      await refresh()
    } catch (error) { setIssue((error as Error).message) }
  }

  const total = files.reduce((sum, file) => sum + file.size, 0)
  return <>
    <h1>{banking ? 'Banking Intelligence' : blockchain ? 'Blockchain Intelligence' : library ? 'Dataset Library' : 'Data Scanner'}</h1>
    {blockchain && <p>Preview an Elliptic upload to choose a compatible graph profile.</p>}
    {banking && <p>Preview a stored CSV and map columns to run the account-level fraud rules.</p>}
    {issue && <p role="alert">{issue}</p>}
    {notice && <p role="status">{notice}</p>}
    {!library && <section className="panel dataset-panel" onDragOver={event => event.preventDefault()} onDrop={event => {
      event.preventDefault()
      if (!busy) select(Array.from(event.dataTransfer.files))
    }}>
      <h2>Upload dataset</h2>
      <p className="muted">Drop files here or select CSV, JSON or ZIP files. Parquet files can be stored for later processing.</p>
      <div className="dataset-controls">
        <label>Files<input type="file" multiple accept=".csv,.zip,.json,.parquet" disabled={busy}
          onChange={event => select(Array.from(event.currentTarget.files ?? []))} /></label>
        <label>Directory<input type="file" multiple ref={directory} disabled={busy}
          onChange={event => select(Array.from(event.currentTarget.files ?? []))} /></label>
        <label>Dataset name<input value={name} maxLength={160} disabled={busy} onChange={event => setName(event.target.value)} /></label>
      </div>
      {!!files.length && <p>{files.length} files · {size(total)}</p>}
      {files.length > 0 && <ul className="dataset-files">{files.map((file, index) => (
        <li key={index}>{file.name} <span className="mono">{size(file.size)}</span></li>
      ))}</ul>}
      {(busy || progress > 0) && <div><progress aria-label="Bytes uploaded" max={total || 1} value={progress} /> <span className="mono">{size(progress)} / {size(total)}</span></div>}
      <div className="actions">
        <button className="button primary" disabled={busy || !name.trim() || !files.length} onClick={start}>Upload or resume</button>
        {busy && <button className="button" onClick={() => upload.current?.abort()}>Pause upload</button>}
      </div>
    </section>}
    {(!library || blockchain) && <Elliptic2Neighborhood key={auth + ':' + initialCluster + '?' + lookupQuery}
      view={blockchain ? 'blockchain-intelligence' : 'data-scanner'} initialCluster={initialCluster} lookupQuery={lookupQuery} />}
    <section className="panel dataset-panel">
      <h2>Stored datasets</h2>
      {items.length === 0 ? <p className="muted">No datasets uploaded.</p> : <div className="table-wrap"><table>
        <thead><tr><th>Dataset</th><th>Files</th><th>Size</th><th>Status</th><th>Actions</th></tr></thead>
        <tbody>{items.map(item => <tr key={item.id}><td>{item.name}</td><td>{item.files.length}</td><td className="mono">
          {size(item.files.reduce((sum, file) => sum + file.size, 0))}</td><td>{item.duplicate_of ? 'Duplicate' :
            item.sha256 ? 'Stored' : item.files.every(file => file.size === file.offset) ? 'Ready to check' : 'Upload incomplete'}</td>
          <td><div className="actions"><button className="button" disabled={busy ||
            item.files.some(file => file.size !== file.offset)} onClick={() => inspect(item)}>Preview</button>
            {item.sha256 && item.files.some(file => /[.](csv|zip)$/i.test(file.name)) &&
              <button className="button" disabled={busy} onClick={() => scan(item.id)}>Quick Scan</button>}
            <button className="button" disabled={busy} onClick={() => remove(item)}>Delete</button></div></td></tr>)}</tbody>
      </table></div>}
    </section>
    {preview && <section className="panel dataset-panel">
      <h2>Dataset preview</h2>
      <p>Type <strong>{preview.type.replaceAll('_', ' ')}</strong> · {preview.status.replaceAll('_', ' ')}</p>
      {preview.type === 'blockchain_addresses' && preview.status === 'sample_matched' &&
        <a className="button" href={'#threat-intelligence/' + previewID}>Review addresses for screening</a>}
      {preview.type === 'elliptic1' && preview.status === 'sample_matched' && <>
        <div className="actions">
          <button className="button" disabled={busy} onClick={() => scan(previewID, 'elliptic1')}>Analyze Elliptic1 graph</button>
          <button className="button" disabled={busy} onClick={() => {
            if (window.confirm('Train an Elliptic1 model using the dataset’s known labels and fixed time partitions?')) scan(previewID, 'elliptic1_train')
          }}>Train Elliptic1 baseline</button>
        </div>
        <div className="dataset-controls">
          <label>Compatible models<select value={model} onChange={event => setModel(event.currentTarget.value)}>
            <option value="">{models.length ? 'Select a model' : 'No trained Elliptic1 model'}</option>
            {models.map(item => <option key={item.id} value={item.id}>{item.version} · {item.training_labels} labels · {item.id.slice(0, 8)}</option>)}
          </select></label>
          <button className="button" disabled={busy || !models.some(item => item.id === model)}
            onClick={() => scan(previewID, 'elliptic1_infer')}>Run model inference</button>
        </div>
      </>}
      {preview.type === 'elliptic2' && preview.status === 'research_sample_matched' &&
        <form onSubmit={event => { event.preventDefault(); scan(previewID, 'elliptic2_research') }}>
          <p className="muted">Uses the supplied cluster membership and edges.csv or a filtered background_edges.csv.</p>
          <div className="dataset-controls">
            <label>Sample size<input type="number" min={1} max={32} required value={researchSample}
              onChange={event => setResearchSample(event.currentTarget.valueAsNumber)} /></label>
            <label>Seed<input type="number" min={0} max={4294967295} required value={researchSeed}
              onChange={event => setResearchSeed(event.currentTarget.valueAsNumber)} /></label>
            <label>Specific component ID<input inputMode="numeric" pattern="[0-9]*" maxLength={20} value={component}
              onChange={event => setComponent(event.currentTarget.value)} /></label>
          </div>
          <div className="actions">
            <button className="button" disabled={busy}>Run Elliptic2 Research Mode</button>
            <button type="button" className="button" disabled={busy || !selectedModel?.quality?.inference_allowed}
              onClick={() => scan(previewID, 'elliptic2_infer')}>Run Elliptic2 inference</button>
          </div>
          <div className="dataset-controls">
            <label>Compatible Elliptic2 model<select value={model} onChange={event => setModel(event.currentTarget.value)}>
              <option value="">{models.length ? 'Select a model' : 'No trained Elliptic2 model'}</option>
              {models.map(item => <option key={item.id} value={item.id}>{item.version} · {item.id.slice(0, 8)}</option>)}
            </select></label>
            {selectedModel?.quality && !selectedModel.quality.inference_allowed && <div>
              <p>Selected model is blocked from inference.</p>
              <ul>{selectedModel.quality.reasons.map(reason => <li key={reason}>{reason}</li>)}</ul>
              <a href={'#scan-history/' + selectedModel.id}>Open model evaluation</a>
            </div>}
            <label>Training sample per source class<input type="number" min={64} max={512} value={trainingSample}
              onChange={event => setTrainingSample(event.currentTarget.valueAsNumber)} /></label>
            <button type="button" className="button" disabled={busy || !Number.isInteger(trainingSample) || trainingSample < 64 || trainingSample > 512}
              onClick={() => { if (window.confirm('Train an Elliptic2 classifier on a stratified sample with cluster-disjoint evaluation?')) scan(previewID, 'elliptic2_train') }}>
              Train Elliptic2 baseline
            </button>
          </div>
        </form>}
      {['custom_csv', 'custom_transactions'].includes(preview.type) && preview.files[0]?.header &&
        <BankMapping key={previewID} file={preview.files[0]} busy={busy} onScan={mapping => scan(previewID, 'banking', mapping)} />}
      {!!preview.missing?.length && <p>Missing files · {preview.missing.join(', ')}</p>}
      {preview.files.map((file, index) => <details key={file.name} open={index === 0}>
        <summary>{file.name}</summary>
        {file.warning && <p>{file.warning}</p>}
        {file.header && <div className="table-wrap"><table><thead><tr>{file.header.map((field, column) => <th key={column}>{field}</th>)}
        </tr></thead><tbody>{file.rows?.map((row, rowIndex) => <tr key={rowIndex}>{row.map((field, column) => <td key={column}>{field}</td>)}</tr>)}</tbody></table></div>}
      </details>)}
    </section>}
  </>
}

function BankMapping({ file, busy, onScan }: {
  file: Sample; busy: boolean; onScan: (mapping: { file: string; columns: Record<string, string> }) => void
}) {
  const headings = file.header ?? []
  const [columns, setColumns] = useState<Record<string, string>>(() => Object.fromEntries(bankFields.map(field => [
    field, headings.find(value => value.trim().toLowerCase() === field ||
      (field === 'id' && value.trim().toLowerCase() === 'transaction_id')) ?? '',
  ])))
  const selected = Object.values(columns).filter(Boolean)
  return <form onSubmit={event => { event.preventDefault(); onScan({ file: file.name.split('/').at(-1) ?? file.name, columns }) }}>
    <h3>Banking column mapping</h3>
    <p className="muted">Use integer minor units and timestamps with timezone offsets. Unmapped columns are excluded from analysis.</p>
    <div className="dataset-controls">
      {bankFields.map(field => <label key={field}>{field.replaceAll('_', ' ')}<select required value={columns[field]}
        onChange={event => setColumns(old => ({ ...old, [field]: event.target.value }))}>
        <option value="">Select a column</option>
        {headings.map((name, index) => <option key={index} value={name}>{name}</option>)}
      </select></label>)}
    </div>
    <button className="button" disabled={busy || new Set(selected).size !== bankFields.length}>Run banking scan</button>
  </form>
}
