import { expect, test } from '@playwright/test'
import { readFileSync } from 'node:fs'

test.beforeEach(async ({ request }) => {
  const reset = await request.post('/api/v1/simulation/reset')
  expect(reset.ok()).toBeTruthy()
})
test('import, live overview, graph, evidence and responsive shell', async ({ page }) => {
  const exceptions: string[] = []
  page.on('pageerror', error => exceptions.push(error.message))
  await page.goto('/')
  await expect(page.getByText('Live connection')).toBeVisible()
  await page.getByRole('link', { name: 'Simulation', exact: true }).click()
  await page.getByRole('button', { name: 'Load demo data' }).click()
  await expect(page.getByRole('status')).toContainText('Accepted 800')
  await page.getByRole('link', { name: 'Overview', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Overview', exact: true })).toBeVisible()
  await expect(page.getByText('800', { exact: true })).toBeVisible()
  await expect(page.getByRole('table').getByRole('row')).toHaveCount(8)
  await page.screenshot({ path: 'test-results/overview.png', fullPage: true })
  await page.getByRole('link', { name: 'Graph explorer' }).click()
  await expect(page.locator('.graph-canvas canvas').first()).toBeVisible()
  await expect(page.locator('.graph-box')).toHaveCSS('background-image', 'none')
  await page.getByRole('textbox', { name: 'Graph account ID' }).fill('AC-00001')
  await page.getByRole('button', { name: 'Focus account' }).click()
  await expect(page.getByLabel('Select a graph node')).toBeVisible()
  await page.getByLabel('Select a graph node').selectOption('AC-00001')
  const inspector = page.getByRole('complementary', { name: 'Graph element details' })
  await expect(inspector.getByRole('heading', { name: 'AC-00001', exact: true })).toBeVisible()
  const graph = await (await page.request.get('/api/v1/graph?account=AC-00001&limit=160')).json()
  const edge = graph.edges[0]
  await inspector.getByRole('region', { name: 'Transfers in this view' }).getByRole('button', { name: new RegExp(edge.id) }).click()
  await expect(inspector.getByRole('heading', { name: edge.id, exact: true })).toBeVisible()
  await expect(inspector.locator('time')).toHaveAttribute('datetime', edge.timestamp)
  await expect(inspector.getByRole('link', { name: 'Inspect transaction' })).toHaveAttribute('href', '#transactions/' + edge.id)
  await expect(inspector.getByRole('button', { name: edge.sender, exact: true }).first()).toBeVisible()
  await page.screenshot({ path: 'test-results/graph-transfer.png', fullPage: true })
  await inspector.getByRole('button', { name: edge.receiver, exact: true }).last().click()
  await expect(inspector.getByRole('heading', { name: edge.receiver, exact: true })).toBeVisible()
  await page.getByLabel('Select a graph transfer').selectOption(edge.id)
  await expect(inspector.getByRole('heading', { name: edge.id, exact: true })).toBeVisible()
  await inspector.getByRole('button', { name: 'Clear selection' }).click()
  await expect(inspector.getByText('Select an account or transfer.')).toBeVisible()
  const day = edge.timestamp.slice(0, 10)
  const from = day + 'T00:00'
  await page.getByLabel('From UTC').fill(from)
  await page.getByRole('button', { name: 'Apply range' }).click()
  await page.getByLabel('Select a graph transfer').selectOption(edge.id)
  const neighbor = edge.sender === 'AC-00001' ? edge.receiver : edge.sender
  await inspector.getByRole('button', { name: neighbor, exact: true }).click()
  await inspector.getByRole('button', { name: 'Focus neighborhood' }).click()
  const focusInput = page.getByRole('textbox', { name: 'Graph account ID' })
  const back = page.getByRole('button', { name: 'Back in graph history' })
  const forward = page.getByRole('button', { name: 'Forward in graph history' })
  await expect(focusInput).toHaveValue(neighbor)
  await expect(inspector.getByRole('heading', { name: neighbor, exact: true })).toBeVisible()
  await back.click()
  await expect(focusInput).toHaveValue('AC-00001')
  await back.click()
  await expect(inspector.getByRole('heading', { name: edge.id, exact: true })).toBeVisible()
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write'])
  await page.getByRole('button', { name: 'Copy graph link' }).click()
  await expect(page.getByRole('status')).toHaveText('Graph link copied.')
  const shared = new URL(await page.evaluate(() => navigator.clipboard.readText()))
  expect(shared.search).toBe('')
  const filters = new URLSearchParams(shared.hash.split('?')[1])
  expect(filters.get('focus')).toBe('AC-00001')
  expect(filters.get('from')).toBe(from)
  expect(filters.get('transfer')).toBe(edge.id)
  const recipient = await page.context().newPage()
  await recipient.addInitScript(() => {
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true, value: { writeText: () => Promise.reject(new Error('Clipboard unavailable')) },
    })
  })
  await recipient.goto(shared.href)
  const recipientInspector = recipient.getByRole('complementary', { name: 'Graph element details' })
  await expect(recipientInspector.getByRole('heading', { name: edge.id, exact: true })).toBeVisible()
  await expect(recipient.getByLabel('From UTC')).toHaveValue(from)
  await recipient.getByRole('button', { name: 'Copy graph link' }).click()
  await expect(recipient.getByLabel('Copy this link')).toHaveValue(shared.href)
  filters.set('transfer', 'TX-NOT-IN-GRAPH')
  filters.set('from', '2025-02-30T00:00')
  shared.hash = 'graph?' + filters.toString()
  await recipient.goto(shared.href)
  await expect(recipientInspector.getByText('This record is outside the current graph view.')).toBeVisible()
  await expect(recipientInspector.getByRole('link', { name: 'Open transaction details' })).toHaveAttribute('href', '#transactions/TX-NOT-IN-GRAPH')
  await expect(recipient.getByLabel('From UTC')).toHaveValue('')
  const cappedGraph = await (await page.request.get('/api/v1/graph?limit=220')).json()
  const olderTransfer = cappedGraph.edges[160]
  shared.hash = 'graph?transfer=' + olderTransfer.id
  await recipient.goto(shared.href)
  await expect(recipientInspector.getByRole('heading', { name: olderTransfer.id, exact: true })).toBeVisible()
  await expect(recipient.getByText(/160 settled transfers shown/)).toBeVisible()
  await recipient.close()
  await forward.click()
  await forward.click()
  await expect(focusInput).toHaveValue(neighbor)
  await page.getByRole('button', { name: 'Clear range' }).click()
  await expect(page.getByLabel('From UTC')).toHaveValue('')
  await back.click()
  await expect(page.getByLabel('From UTC')).toHaveValue(from)
  await focusInput.fill('AC-00001')
  await page.getByRole('button', { name: 'Focus account' }).click()
  await expect(forward).toBeDisabled()
  await page.getByLabel('Select a graph node').selectOption('AC-00001')
  await page.getByRole('button', { name: 'Zoom in' }).click()
  await page.getByRole('checkbox', { name: 'Community outlines' }).check()
  await expect(inspector.locator('.graph-inspector-content')).toHaveCSS('animation-duration', '0.18s')
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await expect(inspector.locator('.graph-inspector-content')).toHaveCSS('animation-name', 'none')
  await page.getByRole('button', { name: 'Fit graph' }).click()
  await page.emulateMedia({ reducedMotion: 'no-preference' })
  await page.evaluate(() => window.scrollTo(0, 0))
  await page.screenshot({ path: 'test-results/graph.png', fullPage: true })
  await page.getByRole('link', { name: 'Investigate account' }).click()
  await expect(page.getByRole('heading', { name: 'AC-00001', exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Generate report' }).click()
  await expect(page.getByText('deterministic', { exact: true })).toBeVisible()
  await page.getByRole('link', { name: 'Alerts center' }).click()
  await page.locator('details.alert-row summary').first().click()
  const alertEvidence = page.locator('.evidence').first()
  await expect(alertEvidence.getByText('What was detected')).toBeVisible()
  await expect(alertEvidence.getByText('Why it matters')).toBeVisible()
  await page.locator('details.alert-row select').first().selectOption('investigating')
  await expect(page.locator('details.alert-row summary').first()).toContainText('investigating')
  await page.getByRole('link', { name: 'Network monitor' }).click()
  await expect(page.getByRole('heading', { name: 'UDP telemetry' })).toBeVisible()
  await expect(page.getByText('Healthy', { exact: true })).toBeVisible()
  await page.getByRole('link', { name: 'Model evaluation' }).click()
  await expect(page.getByRole('heading', { name: 'Isolation Forest' })).toBeVisible()
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('link', { name: 'Overview', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Overview', exact: true })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
  expect(exceptions).toEqual([])
})

test('explains each alert type and retains the original evidence on mobile', async ({ page }) => {
  const types = [
    ['circular_flow', /source or purpose of funds harder to trace/],
    ['rapid_intermediary', /pass-through for stolen or illicit funds/],
    ['repeated_small_payments', /split into smaller transfers/],
    ['velocity_spike', /can indicate an account takeover/],
    ['dense_ring', /hide who ultimately benefits/],
    ['future_pattern', /review the attached evidence/i],
  ] as const
  const items = types.map(([type], i) => ({
    id: 'alert-' + i, type, explanation: 'Recorded evidence for ' + type, status: 'open', severity: 'MEDIUM',
    accounts: ['AC-00001'], transactions: ['TX-001'], evidence: { count: 4 },
    detected_at: '2025-01-01T00:00:00Z', risk_contribution: 24,
  }))
  await page.route('**/api/v1/alerts?*', route => route.fulfill({ json: { items, total: items.length } }))
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/#alerts')
  const rows = page.locator('details.alert-row')
  await expect(rows).toHaveCount(types.length)
  for (const [i, [type, risk]] of types.entries()) {
    const row = rows.nth(i)
    await row.locator('summary').click()
    await expect(row.getByText('Recorded evidence for ' + type)).toBeVisible()
    await expect(row.getByText(risk)).toBeVisible()
    await expect(row.getByRole('link', { name: 'TX-001' })).toHaveAttribute('href', '#transactions/TX-001')
    await row.locator('summary').click()
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
})

test('trace directed paths and inspect the exact transfer on each step', async ({ page, request }) => {
  const demo = readFileSync(new URL('../../datasets/demo-transactions.json', import.meta.url))
  const imported = await request.post('/api/v1/simulation/import?format=json', {
    data: demo, headers: { 'Content-Type': 'application/json' },
  })
  expect(imported.ok()).toBeTruthy()
  await page.goto('/#graph')
  await page.getByText('Trace a directed path', { exact: true }).click()
  const start = page.getByLabel('Start account')
  const destination = page.getByLabel('Destination account')
  const find = page.getByRole('button', { name: 'Find path' })
  await start.selectOption('AC-00001')
  await destination.selectOption('AC-00003')
  await find.click()
  await expect(page.getByRole('status')).toHaveText('2 transfers in the shortest directed path.')
  const steps = page.getByRole('list', { name: 'Transfers on the path' }).getByRole('button')
  await expect(steps).toHaveCount(2)
  await expect(steps.first()).toContainText('demo-0000601')
  await expect(steps.last()).toContainText('demo-0000602')
  await page.getByRole('button', { name: 'Fit path' }).click()
  await steps.last().click()
  await expect(page.getByRole('complementary', { name: 'Graph element details' })
    .getByRole('heading', { name: 'demo-0000602', exact: true })).toBeVisible()
  await expect(steps).toHaveCount(2)
  await start.selectOption('AC-00003')
  await destination.selectOption('AC-00001')
  await find.click()
  await expect(page.getByRole('status')).toHaveText('1 transfer in the shortest directed path.')
  await expect(steps.first()).toContainText('demo-0000603')
  await page.getByRole('textbox', { name: 'Graph account ID' }).fill('AC-00001')
  await page.getByRole('button', { name: 'Focus account' }).click()
  await page.getByText('Trace a directed path', { exact: true }).click()
  await start.selectOption('AC-00001')
  await destination.selectOption('AC-00003')
  await find.click()
  await expect(page.getByRole('status')).toHaveText('No directed path in the current view.')
  await page.getByRole('button', { name: 'Clear path' }).click()
  await expect(page.getByRole('status')).toHaveCount(0)
  await page.setViewportSize({ width: 390, height: 844 })
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
})

test('trace chronological paths at full timestamp precision', async ({ page, request }) => {
  const rows = [
    ['late-shortcut', 'AC-A', 'AC-M', 6],
    ['start-earlier', 'AC-A', 'AC-B', 1],
    ['earlier-arrival', 'AC-B', 'AC-M', 3],
    ['late-parallel', 'AC-B', 'AC-M', 7],
    ['finish', 'AC-M', 'AC-TARGET', 4],
    ['tie-first', 'AC-A', 'AC-E', 2],
    ['tie-second', 'AC-E', 'AC-TIE', 2],
    ['reverse-first', 'AC-A', 'AC-X', 5],
    ['reverse-second', 'AC-X', 'AC-REVERSED', 4],
  ] as const
  const timestamp = (nanosecond: number) => `2025-01-01T00:00:00.00000000${nanosecond}Z`
  const event = (id: string, sender: string, receiver: string, time: number) => ({
    id, sender, receiver, timestamp: timestamp(time), amount_minor: 1_000, currency: 'USD',
    type: 'transfer', source_country: 'US', destination_country: 'US', device_id: 'DEV-TEST', status: 'settled',
  })
  const imported = await request.post('/api/v1/simulation/import?format=json', {
    data: rows.map(([id, sender, receiver, time]) => event(id, sender, receiver, time)),
  })
  expect(imported.ok()).toBeTruthy()
  await page.goto('/#graph')
  await page.getByLabel('From UTC').fill('2025-01-01T00:00')
  await page.getByLabel('To UTC').fill('2025-01-01T00:01')
  await page.getByRole('button', { name: 'Apply range' }).click()
  await page.getByText('Trace a directed path', { exact: true }).click()
  await page.getByLabel('Start account').selectOption('AC-A')
  const destination = page.getByLabel('Destination account')
  await destination.selectOption('AC-TARGET')
  const find = page.getByRole('button', { name: 'Find path' })
  await find.click()
  await expect(page.getByRole('status')).toHaveText('2 transfers in the shortest directed path.')
  await page.getByLabel('Path order').selectOption('chronological')
  await find.click()
  await expect(page.getByRole('status')).toHaveText('3 transfers in the shortest chronological path.')
  const steps = page.getByRole('list', { name: 'Transfers on the path' }).getByRole('button')
  await expect(steps.nth(0)).toContainText('start-earlier')
  await expect(steps.nth(1)).toContainText('earlier-arrival')
  await expect(steps.nth(2)).toContainText('finish')
  await expect(steps.nth(0).locator('time')).toHaveAttribute('datetime', timestamp(1))
  await expect(steps.nth(1).locator('time')).toHaveAttribute('datetime', timestamp(3))
  await expect(steps.nth(2).locator('time')).toHaveAttribute('datetime', timestamp(4))
  await steps.nth(1).click()
  const panel = page.getByRole('complementary', { name: 'Graph element details' })
  await expect(panel.getByRole('heading', { name: 'earlier-arrival', exact: true })).toBeVisible()
  const download = async (format: 'JSON' | 'CSV') => {
    const [file] = await Promise.all([
      page.waitForEvent('download'), page.getByRole('button', { name: 'Export path ' + format }).click(),
    ])
    expect(file.suggestedFilename()).toMatch(new RegExp('^fraudgraph-path-AC-A-AC-TARGET-r\\d+\\.' + format.toLowerCase() + '$'))
    return file.path()
  }
  const jsonPath = await download('JSON')
  const csvPath = await download('CSV')
  const exportedJSON = readFileSync(jsonPath, 'utf8')
  const exportedCSV = readFileSync(csvPath, 'utf8')
  const report = JSON.parse(exportedJSON)
  const snapshot = await (await request.get('/api/v1/graph?limit=160')).json()
  expect(report.schema_version).toBe(1)
  expect(report.graph).toMatchObject({
    revision: snapshot.revision, as_of: snapshot.as_of, focus_account: null,
    since_utc: '2025-01-01T00:00:00.000Z', until_utc: '2025-01-01T00:01:00.000Z',
  })
  expect(report.path).toMatchObject({ source: 'AC-A', destination: 'AC-TARGET', order: 'chronological', selected_transfer_id: 'earlier-arrival' })
  const ids = ['start-earlier', 'earlier-arrival', 'finish']
  const times = [timestamp(1), timestamp(3), timestamp(4)]
  expect(report.path.steps.map((step: { transaction_id: string }) => step.transaction_id)).toEqual(ids)
  expect(report.path.steps.map((step: { timestamp: string }) => step.timestamp)).toEqual(times)
  expect(report.path.steps).toEqual(expect.arrayContaining([expect.objectContaining({ amount_minor: 1000, currency: 'USD' })]))
  const [header, ...csvRows] = exportedCSV.trimEnd().split('\r\n').map(row => row.split(','))
  const records = csvRows.map(values => Object.fromEntries(header.map((column, index) => [column, values[index]])))
  expect(records.map(row => row.transaction_id)).toEqual(ids)
  expect(records.map(row => row.timestamp)).toEqual(times)
  expect(records[1]).toMatchObject({ step: '2', amount_minor: '1000', currency: 'USD', graph_revision: String(snapshot.revision),
    since_utc: report.graph.since_utc, until_utc: report.graph.until_utc, selected_transfer_id: 'earlier-arrival' })
  await page.getByRole('button', { name: 'Clear path' }).click()
  await expect(steps).toHaveCount(0)
  await page.getByRole('button', { name: 'Back in graph history' }).click()
  await expect(steps).toHaveCount(3)
  await expect(panel.getByRole('heading', { name: 'earlier-arrival', exact: true })).toBeVisible()

  await page.context().grantPermissions(['clipboard-read', 'clipboard-write'])
  await page.getByRole('button', { name: 'Copy graph link' }).click()
  await expect(page.getByText('Graph link copied.', { exact: true })).toBeVisible()
  const link = new URL(await page.evaluate(() => navigator.clipboard.readText()))
  const params = new URLSearchParams(link.hash.split('?')[1])
  expect(params.get('pathFrom')).toBe('AC-A')
  expect(params.get('pathTo')).toBe('AC-TARGET')
  expect(params.get('pathOrder')).toBe('chronological')
  expect(params.get('transfer')).toBe('earlier-arrival')
  const recipient = await page.context().newPage()
  await recipient.goto(link.href)
  await expect(recipient.getByLabel('Start account')).toHaveValue('AC-A')
  await expect(recipient.getByLabel('Destination account')).toHaveValue('AC-TARGET')
  await expect(recipient.getByLabel('Path order')).toHaveValue('chronological')
  await expect(recipient.getByLabel('From UTC')).toHaveValue('2025-01-01T00:00')
  await expect(recipient.getByLabel('To UTC')).toHaveValue('2025-01-01T00:01')
  await expect(recipient.getByRole('list', { name: 'Transfers on the path' }).getByRole('button')).toHaveCount(3)
  await expect(recipient.getByRole('complementary', { name: 'Graph element details' })
    .getByRole('heading', { name: 'earlier-arrival', exact: true })).toBeVisible()
  params.set('pathTo', 'AC-NOT-IN-GRAPH')
  link.hash = 'graph?' + params.toString()
  await recipient.goto(link.href)
  await expect(recipient.getByLabel('Destination account')).toHaveValue('AC-NOT-IN-GRAPH')
  await expect(recipient.getByRole('status')).toHaveText('No chronological path in the current view.')
  await recipient.close()
  for (const missing of ['AC-TIE', 'AC-REVERSED']) {
    await destination.selectOption(missing)
    await find.click()
    await expect(page.getByRole('status')).toHaveText('No chronological path in the current view.')
  }
  await expect(page.getByRole('button', { name: 'Export path JSON' })).toHaveCount(0)
  await destination.selectOption('AC-TARGET')
  await find.click()
  await expect(steps).toHaveCount(3)
  const updated = await request.post('/api/v1/simulation/import?format=json', {
    data: [event('new-direct-transfer', 'AC-A', 'AC-TARGET', 8)],
  })
  expect(updated.ok()).toBeTruthy()
  await page.getByRole('button', { name: 'Refresh graph' }).click()
  await expect(steps).toHaveCount(1)
  await expect(steps.first()).toContainText('new-direct-transfer')
  expect(readFileSync(jsonPath, 'utf8')).toBe(exportedJSON)
  expect(readFileSync(csvPath, 'utf8')).toBe(exportedCSV)
})

test('start, pause, resume and stop a live TCP simulation', async ({ page, request }) => {
  await page.goto('/#simulation')
  await page.getByRole('button', { name: 'Start simulation' }).click()
  await expect(page.getByText('running', { exact: true })).toBeVisible()
  const count = async () => (await (await request.get('/api/v1/simulation')).json()).sent as number
  await expect.poll(count).toBeGreaterThan(4)
  await page.getByRole('button', { name: 'Pause' }).click()
  await expect(page.getByText('paused', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Resume' }).click()
  const saved = await count()
  await expect.poll(count).toBeGreaterThan(saved)
  await page.getByRole('button', { name: 'Stop', exact: true }).click()
  await expect(page.getByText('stopped', { exact: true })).toBeVisible()
})

test('shows actual TCP outcomes and identifies rule-based report activity', async ({ page, request }) => {
  const { execFileSync } = await import('node:child_process')
  const { fileURLToPath } = await import('node:url')
  const endpoint = '/api/v1/network'
  const before = await (await request.get(endpoint)).json()
  execFileSync('python3', [
    fileURLToPath(new URL('../../scripts/network-demo.py', import.meta.url)), '--cycle', '--tcp-only',
  ], { env: { ...process.env, FG_TCP_ADDR: '127.0.0.1:19090' } })
  const after = await (await request.get(endpoint)).json()
  expect(after.tcp_accepted - before.tcp_accepted).toBe(3)
  expect(after.tcp_duplicates - before.tcp_duplicates).toBe(1)
  expect(after.tcp_rejected - before.tcp_rejected).toBe(1)
  await page.goto('/#network')
  await expect(page.getByText('Listening', { exact: true })).toBeVisible()
  await expect(page.getByText('19090', { exact: true })).toBeVisible()
  const accepted = page.getByRole('row').filter({ has: page.getByText('accepted', { exact: true }) }).first()
  await expect(accepted).toBeVisible()
  await accepted.getByRole('link').click()
  await expect(page.getByRole('heading', { name: 'Transaction details' })).toBeVisible()
  await page.goto('/#accounts/NET-DEMO-A')
  await page.getByRole('checkbox', { name: 'Use local AI' }).check()
  await page.getByRole('button', { name: 'Generate report' }).click()
  await expect(page.getByText(/Local AI was unavailable/)).toBeVisible()
  await page.getByText('Agent activity · 0 model tool calls').click()
  await expect(page.getByText('get risk score · Rule-based report · completed', { exact: false })).toBeVisible()
})

test('starts both synthetic demos and opens the Elliptic2 lookup from Overview', async ({ page, request }) => {
  await page.goto('/#overview')
  await page.getByRole('button', { name: 'Load demo data' }).click()
  await expect(page.getByRole('status')).toContainText('Accepted 800')
  await expect(page.getByLabel('Network metrics').getByText('800', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Start live simulation' }).click()
  await expect(page.getByRole('status')).toHaveText('Live simulation started over TCP.')
  await expect.poll(async () => (await (await request.get('/api/v1/simulation')).json()).sent).toBeGreaterThan(0)
  await page.getByRole('button', { name: 'Stop live simulation' }).click()
  await expect(page.getByRole('status')).toHaveText('Live simulation stopped.')
  await page.getByRole('link', { name: 'Open Elliptic2 demo' }).click()
  await expect(page).toHaveURL(/#blockchain-intelligence\/23650\?direction=incoming$/)
  await expect(page.getByRole('heading', { name: 'Elliptic2 background graph' })).toBeVisible()
  await expect(page.getByText('Local index is unavailable.', { exact: false })).toBeVisible()
})
