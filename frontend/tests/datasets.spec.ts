import { expect, test } from '@playwright/test'

test('uploads a CSV, reopens its scan, and exports the result', async ({ page }) => {
  await page.goto('/')
  await page.getByRole('link', { name: 'Data Scanner' }).click()
  await page.getByLabel('Files', { exact: true }).setInputFiles({
    name: 'synthetic-addresses.csv',
    mimeType: 'text/csv',
    buffer: Buffer.from('blockchain,address\nbitcoin,synthetic-example\nethereum,synthetic-example\n'),
  })
  await page.getByRole('button', { name: 'Upload or resume' }).click()
  await expect(page.getByRole('heading', { name: 'Dataset preview' })).toBeVisible()
  await expect(page.getByText('blockchain addresses', { exact: true })).toBeVisible()
  await page.getByRole('link', { name: 'Dataset Library' }).click()
  await page.getByRole('button', { name: 'Quick Scan' }).click()
  await expect(page.getByRole('status')).toContainText('completed · complete · 2 records')
  const [download] = await Promise.all([
    page.waitForEvent('download'),
    page.getByRole('button', { name: 'Export JSON' }).click(),
  ])
  expect(download.suggestedFilename()).toMatch(/^fraudgraph-[a-f0-9]{32}\.json$/)
  await page.getByRole('link', { name: 'Back to Scan History' }).click()
  await page.getByRole('link', { name: 'synthetic-addresses.csv' }).click()
  await expect(page.getByRole('status')).toContainText('2 records')
})

test('maps a banking CSV, deduplicates rows, and exports a report', async ({ page }) => {
  await page.goto('/#data-scanner')
  const ts = '2025-01-01T00:00:00Z'
  const row = 'fixture1,account1,account2,1000,USD,' + ts + ',transfer,US,US,device1,settled'
  await page.getByLabel('Files', { exact: true }).setInputFiles({
    name: 'synthetic-bank.csv', mimeType: 'text/csv',
    buffer: Buffer.from('id,sender,receiver,amount_minor,currency,timestamp,type,source_country,destination_country,device_id,status\n' + row + '\n' + row + '\n'),
  })
  await page.getByRole('button', { name: 'Upload or resume' }).click()
  await page.getByRole('button', { name: 'Run banking scan' }).click()
  await expect(page.getByRole('status')).toContainText('completed · complete · 2 records')
  await expect(page.getByText('1 transactions · 2 accounts · 1 repeat records skipped')).toBeVisible()
  const [download] = await Promise.all([
    page.waitForEvent('download'),
    page.getByRole('button', { name: 'Export findings CSV' }).click(),
  ])
  expect(download.suggestedFilename()).toMatch(/\.csv$/)
  const pdf = await page.pdf({ format: 'A4' })
  expect(pdf.subarray(0, 4).toString()).toBe('%PDF')
})

test('renders a bounded Elliptic1 transaction neighborhood', async ({ page }) => {
  await page.goto('/#data-scanner')
  await page.getByLabel('Files', { exact: true }).setInputFiles([
    { name: 'elliptic_txs_classes.csv', mimeType: 'text/csv', buffer: Buffer.from('txId,class\n10,unknown\n11,2\n') },
    { name: 'elliptic_txs_edgelist.csv', mimeType: 'text/csv', buffer: Buffer.from('txId1,txId2\n10,11\n') },
    { name: 'elliptic_txs_features.csv', mimeType: 'text/csv', buffer: Buffer.from('10,1' + ',0'.repeat(165) + '\n11,2' + ',0'.repeat(165) + '\n') },
  ])
  await page.getByRole('button', { name: 'Upload or resume' }).click()
  await page.getByRole('button', { name: 'Analyze Elliptic1 graph' }).click()
  await expect(page.getByRole('heading', { name: 'Directed transaction graph' })).toBeVisible()
  await expect(page.getByLabel('Elliptic1 transaction neighborhood').locator('canvas').first()).toBeVisible()
  await expect(page.getByText(/2 transactions · 1 directed edges/)).toBeVisible()
  await expect(page.getByText(/unknown 1/)).toBeVisible()
})

test('previews a Chainabuse request without sending or spending quota', async ({ page }) => {
  await page.goto('/#threat-intelligence')
  await page.getByLabel('Public wallet address').fill('0x0000000000000000000000000000000000000001')
  await page.getByRole('button', { name: 'Preview request' }).click()
  await expect(page.getByText(/1 expected request/)).toBeVisible()
  await expect(page.getByRole('button', { name: 'Approve and send to Chainabuse' })).toHaveCount(0)
})

test('opens a selected Elliptic2 cluster in the background index', async ({ page }) => {
  const cluster = '18446744073709551615'
  await page.goto('/#data-scanner')
  const csv = (name: string, content: string) => ({ name, mimeType: 'text/csv', buffer: Buffer.from(content) })
  await page.getByLabel('Files', { exact: true }).setInputFiles([
    csv('connected_components.csv', 'ccId,ccLabel\n45,suspicious\n46,licit\n'),
    csv('nodes.csv', 'clId,ccId\n' + cluster + ',45\n12,45\n22,46\n'),
    csv('edges.csv', 'clId1,clId2\n' + cluster + ',12\n12,22\n'),
  ])
  await page.getByRole('button', { name: 'Upload or resume' }).click()
  await page.getByLabel('Specific component ID').fill('45')
  await page.getByRole('button', { name: 'Run Elliptic2 Research Mode' }).click()
  await expect(page.getByRole('heading', { name: 'Sampled cluster subgraphs' })).toBeVisible()
  await expect(page.getByLabel('Elliptic2 cluster subgraph').locator('canvas').first()).toBeVisible()
  await expect(page.getByText(/edges from edges.csv/)).toBeVisible()
  await expect(page.getByText(/suspicious · 2 clusters · 1 unique directed edges/)).toBeVisible()

  const lookup = page.getByRole('link', { name: 'Look up indexed edges' })
  await expect(lookup).toHaveCount(0)
  await page.getByLabel('Cluster in subgraph').selectOption(cluster)
  await expect(lookup).toHaveAttribute('href', '#blockchain-intelligence/' + cluster)
  const requestedClusters: (string | null)[] = []
  await page.route('**/api/v1/elliptic2/neighborhood?*', async route => {
    const params = new URL(route.request().url()).searchParams
    requestedClusters.push(params.get('cluster'))
    expect(params.get('direction')).toBe('outgoing')
    expect(params.get('offset')).toBe('0')
    await route.fulfill({ json: { cluster, direction: 'outgoing', offset: 0,
      edges: [{ source: cluster, target: '12', transaction_id: '400' }] } })
  })
  await lookup.click()
  const panel = page.getByRole('region', { name: 'Elliptic2 background graph' })
  await expect(panel.getByText(/Local index is unavailable/)).toBeVisible()
  expect(requestedClusters).toEqual([])
  await page.goBack()
  await expect(page.getByRole('heading', { name: 'Sampled cluster subgraphs' })).toBeVisible()

  await page.route('**/api/v1/elliptic2/index', route => route.fulfill({
    json: { configured: true, index: { rows: 1, version: 1, csv_crc32: '0a0a0a0a' } },
  }))
  await page.getByLabel('Cluster in subgraph').selectOption(cluster)
  await lookup.click()
  await expect(panel.getByLabel('Cluster ID')).toHaveValue(cluster)
  await expect(panel.getByText(/Source background_edges.csv · 1 indexed edges · index v1 · CRC32 0a0a0a0a/)).toBeVisible()
  await expect(panel.getByRole('cell', { name: cluster, exact: true })).toBeVisible()
  await page.reload()
  await expect(panel.getByRole('cell', { name: cluster, exact: true })).toBeVisible()
  expect(requestedClusters).toEqual([cluster, cluster])
})

test('follows indexed edge endpoints and restores direction and page from the URL', async ({ page }) => {
  const source = '18446744073709551615'
  const target = '42'
  await page.route('**/api/v1/elliptic2/index', route => route.fulfill({
    json: { configured: true, index: { rows: 51, version: 1, csv_crc32: '0a0a0a0a' } },
  }))
  await page.route('**/api/v1/elliptic2/neighborhood?*', route => {
    const params = new URL(route.request().url()).searchParams
    const cluster = params.get('cluster')
    const direction = params.get('direction')
    const offset = Number(params.get('offset'))
    const count = cluster === target && direction === 'incoming' && offset === 0 ? 50 : 1
    return route.fulfill({ json: { cluster, direction, offset, next_offset: count === 50 ? 50 : undefined,
      edges: Array.from({ length: count }, (_, i) => ({ source, target, transaction_id: String(400 + offset + i) })) } })
  })

  await page.goto('/#data-scanner')
  const panel = page.getByRole('region', { name: 'Elliptic2 background graph' })
  await panel.getByLabel('Cluster ID').fill(source)
  await panel.getByRole('button', { name: 'Find edges' }).click()
  await expect(page).toHaveURL('/#data-scanner/' + source + '?direction=outgoing')
  const first = panel.getByRole('row').filter({ has: page.getByRole('cell', { name: '400', exact: true }) })
  await first.getByRole('link', { name: target, exact: true }).click()
  await expect(page).toHaveURL(/#data-scanner\/42\?direction=incoming$/)
  await expect(panel.getByLabel('Direction')).toHaveValue('incoming')
  await expect(panel.getByText('rows 1–50', { exact: false })).toBeVisible()

  await panel.getByRole('button', { name: 'Next page' }).click()
  await expect(page).toHaveURL(/#data-scanner\/42\?direction=incoming&offset=50$/)
  await page.reload()
  const next = panel.getByRole('row').filter({ has: page.getByRole('cell', { name: '450', exact: true }) })
  await expect(next).toBeVisible()
  await next.getByRole('link', { name: source, exact: true }).press('Enter')
  await expect(panel.getByLabel('Cluster ID')).toHaveValue(source)
  await expect(panel.getByLabel('Direction')).toHaveValue('outgoing')

  await page.goBack()
  await expect(panel.getByLabel('Cluster ID')).toHaveValue(target)
  await expect(panel.getByLabel('Direction')).toHaveValue('incoming')
  await expect(next).toBeVisible()
  await panel.getByRole('button', { name: 'Previous page' }).click()
  await expect(first).toBeVisible()
  await expect(page).toHaveURL(/#data-scanner\/42\?direction=incoming$/)
})

test('trains only after confirmation and selects the versioned Elliptic1 model', async ({ page }) => {
  await page.goto('/#data-scanner')
  const csv = (name: string, content: string) => ({ name, mimeType: 'text/csv', buffer: Buffer.from(content) })
  const seeds = [1, 30, 40].flatMap((step, index) =>
    [10, 11, 12].map((offset, j) => ({ id: index * 100 + offset, step, label: ['1', '2', 'unknown'][j] })))
  const features = seeds.map(n => n.id + ',' + n.step + ',0'.repeat(165)).join('\n') + '\n'
  const classes = 'txId,class\n' + seeds.map(n => n.id + ',' + n.label).join('\n') + '\n'
  const edges = 'txId1,txId2\n10,11\n10,12\n110,111\n110,112\n210,211\n210,212\n'
  await page.getByLabel('Files', { exact: true }).setInputFiles([
    csv('elliptic_txs_classes.csv', classes),
    csv('elliptic_txs_features.csv', features),
    csv('elliptic_txs_edgelist.csv', edges),
  ])
  await page.getByLabel('Dataset name').fill('Synthetic temporal split example')
  await page.getByRole('button', { name: 'Upload or resume' }).click()
  await expect(page.getByRole('button', { name: 'Run model inference' })).toBeDisabled()
  page.once('dialog', dialog => dialog.accept())
  await page.getByRole('button', { name: 'Train Elliptic1 baseline' }).click()
  await expect(page.getByRole('heading', { name: 'Held-out model evaluation' })).toBeVisible()
  await expect(page.getByText(/2 training labels · 2 calibration labels/)).toBeVisible()
  await page.getByRole('link', { name: 'Blockchain Intelligence' }).click()
  const row = page.getByRole('row').filter({ hasText: 'Synthetic temporal split example' })
  await row.getByRole('button', { name: 'Preview' }).click()
  const select = page.getByLabel('Compatible models')
  await expect(select.getByRole('option')).toHaveCount(2)
  await select.selectOption({ index: 1 })
  await page.getByRole('button', { name: 'Run model inference' }).click()
  await expect(page.getByRole('heading', { name: 'Model predictions' })).toBeVisible()
  await expect(page.getByText(/of 9 transactions flagged/)).toBeVisible()
})

test('trains and scores clusters with an explicit Elliptic2 model selection', async ({ page }) => {
  await page.goto('/#data-scanner')
  const csv = (name: string, content: string) => ({ name, mimeType: 'text/csv', buffer: Buffer.from(content) })
  const labels = ['ccId,ccLabel']
  const nodes = ['clId,ccId']
  const edges = ['clId1,clId2']
  for (let i = 0; i < 240; i++) {
    const long = i % 2 === 0
    labels.push(i + ',' + (long ? 'suspicious' : 'licit'))
    nodes.push(i * 4 + ',' + i, i * 4 + 1 + ',' + i)
    edges.push(i * 4 + ',' + (i * 4 + 1))
    if (long) {
      nodes.push(i * 4 + 2 + ',' + i)
      edges.push(i * 4 + 1 + ',' + (i * 4 + 2))
    }
  }
  await page.getByLabel('Files', { exact: true }).setInputFiles([
    csv('connected_components.csv', labels.join('\n') + '\n'),
    csv('nodes.csv', nodes.join('\n') + '\n'),
    csv('edges.csv', edges.join('\n') + '\n'),
  ])
  await page.getByLabel('Dataset name').fill('Synthetic labeled cluster fixture')
  await page.getByRole('button', { name: 'Upload or resume' }).click()
  page.once('dialog', dialog => dialog.accept())
  await page.getByRole('button', { name: 'Train Elliptic2 baseline' }).click()
  await expect(page.getByRole('heading', { name: 'Held-out model evaluation' })).toBeVisible()
  await page.getByRole('link', { name: 'Blockchain Intelligence' }).click()
  await page.getByRole('row').filter({ hasText: 'Synthetic labeled cluster fixture' }).getByRole('button', { name: 'Preview' }).click()
  const select = page.getByLabel('Compatible Elliptic2 model')
  await expect(select.getByRole('option')).toHaveCount(2)
  await select.selectOption({ index: 1 })
  await page.getByRole('button', { name: 'Run Elliptic2 inference' }).click()
  await expect(page.getByRole('heading', { name: 'Model predictions' })).toBeVisible()
  await expect(page.getByText(/of 8 components flagged/)).toBeVisible()
})

test('explains and enforces a failed Elliptic2 quality check', async ({ page }) => {
  await page.goto('/#data-scanner')
  const csv = (name: string, content: string) => ({ name, mimeType: 'text/csv', buffer: Buffer.from(content) })
  const labels = ['ccId,ccLabel']
  const nodes = ['clId,ccId']
  const edges = ['clId1,clId2']
  for (let i = 0; i < 240; i++) {
    labels.push(i + ',' + (i % 2 === 0 ? 'suspicious' : 'licit'))
    nodes.push(i * 2 + ',' + i, i * 2 + 1 + ',' + i)
    edges.push(i * 2 + ',' + (i * 2 + 1))
  }
  await page.getByLabel('Files', { exact: true }).setInputFiles([
    csv('connected_components.csv', labels.join('\n') + '\n'),
    csv('nodes.csv', nodes.join('\n') + '\n'),
    csv('edges.csv', edges.join('\n') + '\n'),
  ])
  const name = 'Synthetic indistinguishable clusters'
  await page.getByLabel('Dataset name').fill(name)
  await page.getByRole('button', { name: 'Upload or resume' }).click()
  page.once('dialog', dialog => dialog.accept())
  await page.getByRole('button', { name: 'Train Elliptic2 baseline' }).click()
  await expect(page.getByText('Blocked from Elliptic2 inference.')).toBeVisible()
  await expect(page.getByText(/Calibration could not find a threshold/)).toBeVisible()
  const model = page.url().split('/').at(-1)
  await page.getByRole('link', { name: 'Blockchain Intelligence' }).click()
  await page.getByRole('row').filter({ hasText: name }).getByRole('button', { name: 'Preview' }).click()
  await page.getByLabel('Compatible Elliptic2 model').selectOption({ value: model })
  await expect(page.getByRole('button', { name: 'Run Elliptic2 inference' })).toBeDisabled()
  await expect(page.getByText('Selected model is blocked from inference.')).toBeVisible()
  const list = await page.request.get('/api/v1/datasets?limit=128')
  const dataset = (await list.json()).items.find((item: { name: string }) => item.name === name)
  const rejected = await page.request.post('/api/v1/scans', {
    data: { dataset_id: dataset.id, profile: 'elliptic2_infer', research: { sample: 8, seed: 42 }, model_id: model },
  })
  expect(rejected.status()).toBe(422)
  expect((await rejected.json()).error).toContain('model is blocked from inference')
})

test('loads the default Elliptic2 records without submitting the search form', async ({ page }) => {
  const errors: string[] = []
  page.on('pageerror', error => errors.push(error.message))
  await page.route('**/api/v1/elliptic2/index', route => route.fulfill({
    json: { configured: true, index: { rows: 2, version: 1, csv_crc32: '0a0a0a0a' } },
  }))
  await page.route('**/api/v1/elliptic2/neighborhood?*', route => {
    const params = new URL(route.request().url()).searchParams
    expect(params.get('cluster')).toBe('23650')
    expect(params.get('direction')).toBe('incoming')
    return route.fulfill({
      json: { cluster: '23650', direction: 'incoming', offset: 0,
        edges: [{ source: '12', target: '23650', transaction_id: '400' },
          { source: '12', target: '23650', transaction_id: '401' }] },
    })
  })

  await page.goto('/#overview')
  await page.getByRole('link', { name: 'Blockchain Intelligence', exact: true }).click()
  const records = page.getByRole('table', { name: 'Elliptic2 neighborhood edges' })
  await expect(records.getByRole('cell', { name: '400' })).toBeVisible()
  await page.goBack()
  await page.getByRole('link', { name: 'Open Elliptic2 demo' }).click()
  await expect(records.getByRole('cell', { name: '400' })).toBeVisible()
  await expect(page.getByLabel('Directed Elliptic2 cluster graph').locator('canvas').first()).toBeVisible()
  await page.getByLabel('Inspect graph element').selectOption('pair:0')
  const details = page.getByLabel('Elliptic2 graph details')
  await expect(details.getByText('2 transfers on this page', { exact: false })).toBeVisible()
  await expect(details.getByText('401', { exact: true })).toBeVisible()
  await expect.poll(() => page.locator('.graph-pulses').evaluate((canvas: HTMLCanvasElement) => canvas.width)).toBeGreaterThan(300)
  expect(errors).toEqual([])
})

test('explores both directions of the complete Elliptic2 index inside Graph Explorer', async ({ page }) => {
  const peer = '18446744073709551615'
  await page.route('**/api/v1/elliptic2/index', route => route.fulfill({
    json: { configured: true, index: { rows: 102, version: 1, csv_crc32: '0a0a0a0a' } },
  }))
  await page.route('**/api/v1/elliptic2/neighborhood?*', route => {
    const params = new URL(route.request().url()).searchParams
    const cluster = params.get('cluster')
    const direction = params.get('direction')
    const offset = Number(params.get('offset'))
    const incoming = direction === 'incoming'
    const rows = incoming && offset === 0 ? 50 : 1
    return route.fulfill({ json: { cluster, direction, offset, next_offset: rows === 50 ? 50 : undefined,
      edges: Array.from({ length: rows }, (_, i) => ({
        source: incoming ? '12' : cluster, target: incoming ? cluster : '27',
        transaction_id: String((incoming ? 400 : 500) + offset + i),
      })),
    } })
  })
  await page.goto('/#graph')
  await page.getByRole('link', { name: 'Elliptic2', exact: true }).click()
  await expect(page.getByLabel('Direction')).toHaveValue('both')
  await expect(page.getByLabel('Elliptic2 graph details')).toContainText('51 transfers')
  await page.getByRole('button', { name: 'Next page' }).click()
  await expect(page).toHaveURL(/#graph\/23650\?dataset=elliptic2&direction=both&offset=50$/)
  await expect(page.getByRole('cell', { name: '450', exact: true })).toBeVisible()
  await page.getByLabel('Cluster ID').fill(peer)
  await page.getByRole('button', { name: 'Find edges' }).click()
  await expect(page).toHaveURL(new RegExp('#graph/' + peer + '\\?dataset=elliptic2&direction=both$'))
  await expect(page.getByLabel('Inspect graph element')).toHaveValue('cluster:' + peer)
  await page.getByRole('link', { name: 'Transaction graph', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Transaction graph' })).toBeVisible()
})
