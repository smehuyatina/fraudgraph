export type DownloadFormat = 'json' | 'csv'

export function downloadText(filename: string, body: string, format: DownloadFormat) {
  const url = URL.createObjectURL(new Blob([body], {
    type: format === 'csv' ? 'text/csv;charset=utf-8' : 'application/json',
  }))
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.append(link)
  try {
    link.click()
  } finally {
    link.remove()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }
}
