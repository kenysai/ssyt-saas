// Shared CSV/Excel file parsing for batch-import features.
// Parses the file into a header row + raw string rows, handling GBK-encoded CSV fallback.
// Header cells may be bilingual, e.g. "name/名称(Name)" — only the part before the
// first "/" is used for matching, so sample files downloaded via downloadSampleFile()
// can be filled in and re-uploaded as-is.
export async function parseTableFile(file: File): Promise<{ headers: string[]; rows: string[][] }> {
  const buf = await file.arrayBuffer()
  let headers: string[]
  let rows: string[][]
  if (/\.xlsx?$/i.test(file.name)) {
    const XLSX = await import('xlsx')
    const wb = XLSX.read(buf, { type: 'array' })
    const sheet = wb.Sheets[wb.SheetNames[0]]
    const matrix = XLSX.utils.sheet_to_json<unknown[]>(sheet, { header: 1, blankrows: false, defval: '', raw: false })
    const all = matrix.map((r) => r.map((v) => String(v ?? '')))
    headers = (all.shift() ?? []).map((h) => h.trim().toLowerCase().split('/')[0])
    rows = all.filter((r) => r.some((v) => v.trim()))
  } else {
    let text = new TextDecoder('utf-8').decode(buf)
    if (text.includes('�')) text = new TextDecoder('gbk').decode(buf)
    const lines = text.split(/\r?\n/).filter((l) => l.trim())
    headers = (lines.shift()?.split(',') ?? []).map((h) => h.trim().toLowerCase().split('/')[0])
    rows = lines.map((l) => l.split(','))
  }
  return { headers, rows }
}

export function cleanText(s: string): string {
  return s.replace(/[ \uFEFF\u200B\u3000]/g, ' ').trim()
}

export interface SampleColumn {
  key: string
  zh: string
  en: string
}

// Generates and downloads a bilingual .xlsx template for a batch-import dialog.
// Header cells are formatted as "key/中文(English)" so the file can be filled in
// and re-uploaded directly (parseTableFile only matches on the part before "/").
export async function downloadSampleFile(fileName: string, columns: SampleColumn[], exampleRow?: string[]): Promise<void> {
  const XLSX = await import('xlsx')
  const header = columns.map((c) => `${c.key}/${c.zh}(${c.en})`)
  const data: string[][] = [header]
  if (exampleRow) data.push(exampleRow)
  const ws = XLSX.utils.aoa_to_sheet(data)
  const wb = XLSX.utils.book_new()
  XLSX.utils.book_append_sheet(wb, ws, 'Sheet1')
  const buf = XLSX.write(wb, { bookType: 'xlsx', type: 'array' })
  const blob = new Blob([buf], { type: 'application/octet-stream' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = fileName
  a.click()
  URL.revokeObjectURL(url)
}
