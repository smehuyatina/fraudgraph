import { defineConfig, devices } from '@playwright/test'
import { fileURLToPath } from 'node:url'
import { rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const datasetTestRoot = join(tmpdir(), 'fraudgraph-test-' + process.pid)
process.once('exit', () => rmSync(datasetTestRoot, { recursive: true, force: true }))

const baseURL = 'http://127.0.0.1:18080'
export default defineConfig({
  testDir: './tests',
  workers: 1,
  timeout: 30000,
  reporter: 'list',
  use: { ...devices['Desktop Chrome'], baseURL, trace: 'retain-on-failure' },
  webServer: {
    command: 'go run ./cmd/fraudgraph',
    cwd: fileURLToPath(new URL('../backend', import.meta.url)),
    env: {
      FG_HTTP_ADDR: '127.0.0.1:18080', FG_TCP_ADDR: '127.0.0.1:19090', FG_UDP_ADDR: '127.0.0.1:19091',
      FG_DATASET_ROOT: datasetTestRoot, FG_ELLIPTIC2_INDEX: '',
      CHAINABUSE_API_KEY: '', FG_OLLAMA_MODEL: '',
      FG_WEB_ROOT: fileURLToPath(new URL('./dist', import.meta.url)),
    },
    url: baseURL + '/healthz',
    reuseExistingServer: false,
  },
})
