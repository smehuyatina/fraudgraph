import demoURL from '../../../datasets/demo-transactions.json?url'
import type { SimulationConfig } from '../types'
import { api } from './api'

export const defaultSimulation: SimulationConfig = { accounts: 128, rate: 20, seed: 42, scenario: 'mixed' }

export async function importTransactions(body: Blob, format: string) {
  const { results } = await api<{ results: { status: string }[] }>('/simulation/import?format=' + format, { method: 'POST', body })
  const count = (status: string) => results.filter(row => row.status === status).length
  return 'Accepted ' + count('accepted') + ' · Duplicates ' + count('duplicate') + ' · Rejected ' + count('rejected') + ' · Retry ' + count('retry')
}

export async function loadDemoTransactions() {
  const response = await fetch(demoURL)
  if (!response.ok) throw new Error('Demo dataset unavailable')
  return importTransactions(await response.blob(), 'json')
}
