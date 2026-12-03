import { lazy, StrictMode, Suspense, useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { Activity, Boxes, ChartNoAxesCombined, CircleDot, Database, FileScan, FlaskConical, History, KeyRound, Network as NetworkIcon, PanelTop, Radio, ShieldAlert, Users, X } from 'lucide-react'
import { useStream } from './hooks/useData'
import { setToken } from './services/api'
import { Accounts, Alerts, Transactions } from './pages/Records'
import { Network, Simulation } from './pages/Operations'
import { Evaluation } from './pages/Evaluation'
import './style.css'

const Intelligence = lazy(() => import('./pages/Intelligence'))
const Scans = lazy(() => import('./pages/Scans'))
const Datasets = lazy(() => import('./pages/Datasets'))
const Graph = lazy(() => import('./pages/Graph'))
const Elliptic2Explorer = lazy(() => import('./pages/Elliptic2Neighborhood').then(module => ({ default: module.Elliptic2Explorer })))
const Overview = lazy(() => import('./pages/Overview').then(module => ({ default: module.Overview })))

const navigation = [
  { name: 'Monitor', links: [
    ['overview', 'Overview', PanelTop], ['transactions', 'Transactions', Activity], ['alerts', 'Alerts center', ShieldAlert],
  ] },
  { name: 'Investigate', links: [
    ['graph', 'Graph explorer', NetworkIcon], ['accounts', 'Accounts', Users],
    ['threat-intelligence', 'Threat Intelligence', ShieldAlert], ['banking-intelligence', 'Banking Intelligence', Activity], ['blockchain-intelligence', 'Blockchain Intelligence', NetworkIcon],
  ] },
  { name: 'Datasets', links: [
    ['data-scanner', 'Data Scanner', FileScan], ['dataset-library', 'Dataset Library', Database], ['scan-history', 'Scan History', History], ['investigation-reports', 'Investigation Reports', FileScan],
  ] },
  { name: 'Operations', links: [
    ['simulation', 'Simulation', FlaskConical], ['network', 'Network monitor', Radio], ['evaluation', 'Model evaluation', ChartNoAxesCombined],
  ] },
] as const
function routeFromHash() {
  const fragment = location.hash.slice(1)
  const [section] = fragment.split(/[/?]/, 1)
  const hasQuery = section === 'graph' || section === 'data-scanner' || section === 'blockchain-intelligence'
  const boundary = hasQuery ? fragment.indexOf('?') : -1
  const path = boundary < 0 ? fragment : fragment.slice(0, boundary)
  const [view = 'overview', id = ''] = path.split('/')
  return { view: view || 'overview', id, routeQuery: boundary < 0 ? '' : fragment.slice(boundary + 1) }
}

function App() {
  const [route, setRoute] = useState(routeFromHash)
  const [auth, setAuth] = useState(0)
  const [refresh, setRefresh] = useState(0)
  const [accessOpen, setAccessOpen] = useState(false)
  const [secret, setSecret] = useState('')
  const { live, revision, network, heartbeat } = useStream(auth)
  const update = () => setRefresh(n => n + 1)
  const version = [auth, revision, refresh].join(':')
  useEffect(() => {
    const change = ({ oldURL }: HashChangeEvent) => {
      const next = routeFromHash()
      setRoute(next)
      const [previous] = new URL(oldURL).hash.slice(1).split(/[/?]/, 1)
      if (previous !== next.view || (next.view !== 'data-scanner' && next.view !== 'blockchain-intelligence')) {
        window.scrollTo(0, 0)
      }
    }
    addEventListener('hashchange', change)
    return () => removeEventListener('hashchange', change)
  }, [])
  const { view, id, routeQuery } = route
  const name = navigation.map(group => group.links.find(item => item[0] === view)?.[1]).find(Boolean) || 'Overview'
  const key = view + '/' + id
  return <div className="app">
    <aside className="sidebar">
      <a className="brand" href="#overview"><span className="brand-icon"><Boxes size={18} strokeWidth={1.7} /></span><span>FraudGraph<small>Investigation console</small></span></a>
      <nav aria-label="Primary">{navigation.map(group => <div className="nav-group" key={group.name}><p>{group.name}</p>
        {group.links.map(([href, label, Icon]) => <a href={'#' + href} key={href} className={href === view ? 'selected' : ''} aria-current={href === view ? 'page' : undefined}><Icon size={15} strokeWidth={1.75} />{label}</a>)}
      </div>)}</nav>
      <div className="sidebar-footer"><span className="sandbox-icon"><FlaskConical size={15} /></span><div><b>Demo workspace</b><small>Local investigation</small></div></div>
    </aside>
    <div className="workspace">
      <div className="topbar"><div className="breadcrumb"><span>Workspace</span><span>/</span><b>{name}</b></div>
        <div className="actions"><span className={'live-tag ' + (live ? 'on' : '')}><i />{live ? 'Live connection' : 'Connecting'}</span><button className="icon-button" aria-label="API access" title="API access" onClick={() => setAccessOpen(value => !value)}><KeyRound size={15} /></button></div>
      </div>
      {accessOpen && <form className="access-popover panel" onSubmit={e => { e.preventDefault(); setToken(secret); setAuth(n => n + 1); setSecret(''); setAccessOpen(false) }}>
        <div className="actions"><strong>API access</strong><button type="button" className="icon-button" aria-label="Close API access" onClick={() => setAccessOpen(false)}><X size={16} /></button></div>
        <label>API token<input type="password" value={secret} onChange={e => setSecret(e.target.value)} autoComplete="off" maxLength={256} /></label><button className="button primary">Apply token</button>
      </form>}
      <main>
        <Suspense fallback={<p className="muted" role="status">Loading view…</p>}>{view === 'transactions' ? <Transactions key={key} id={id} version={version} />
          : view === 'alerts' ? <Alerts key={key} id={id} version={version} refresh={update} />
          : view === 'accounts' ? <Accounts key={key} id={id} version={version} />
          : view === 'simulation' ? <Simulation version={version + ':' + heartbeat} refresh={update} />
          : view === 'network' ? <Network data={network} version={version} />
          : view === 'evaluation' ? <Evaluation version={version} />
          : view === 'threat-intelligence' ? <Intelligence key={key} id={id} auth={auth} />
          : view === 'scan-history' || view === 'investigation-reports' ? <Scans key={key} id={id} auth={auth} reports={view === 'investigation-reports'} />
          : view === 'data-scanner' || view === 'dataset-library' || view === 'banking-intelligence' || view === 'blockchain-intelligence' ? <Datasets key={view} library={view !== 'data-scanner'} banking={view === 'banking-intelligence'} blockchain={view === 'blockchain-intelligence'} initialCluster={id} lookupQuery={routeQuery} auth={auth} />
          : view === 'graph' ? (new URLSearchParams(routeQuery).get('dataset') === 'elliptic2'
            ? <Elliptic2Explorer cluster={id} lookupQuery={routeQuery} auth={auth} />
            : <Graph key={key + '?' + routeQuery} id={id} graphQuery={routeQuery} version={version} />)
          : <Overview version={version} auth={auth} network={network} refresh={update} />}</Suspense>
        <footer className="main-footer"><span><CircleDot size={13} /> FraudGraph</span><span>Risk indicators require investigation</span></footer>
      </main>
    </div>
  </div>
}
createRoot(document.getElementById('root')!).render(<StrictMode><App /></StrictMode>)
