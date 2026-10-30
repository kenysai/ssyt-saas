// Shared CSV/Excel file parsing for batch-import features.
// Parses the file into a header row + raw string rows, handling GBK-encoded CSV fallback.
// Header cells may be bilingual, e.g. "name/名称(Name)" — only the part before the
// first "/" is used for matching, so sample files downloaded via downloadSampleFile()
// can be filled in and re-uploaded as-is.
export function parseCsvLine(line: string): string[] {
  const out: string[] = []
  let cur = ''
  let inQuotes = false
  for (let i = 0; i < line.length; i++) {
    const ch = line[i]
    if (inQuotes) {
      if (ch === '"') {
        if (i + 1 < line.length && line[i + 1] === '"') {
          cur += '"'
          i++
        } else {
          inQuotes = false
        }
      } else {
        cur += ch
      }
    } else if (ch === '"') {
      inQuotes = true
    } else if (ch === ',') {
      out.push(cur)
      cur = ''
    } else {
      cur += ch
    }
  }
  out.push(cur)
  return out
}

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
    if (text.includes('\uFFFD')) text = new TextDecoder('gbk').decode(buf)
    const lines = text.split(/\r?\n/).filter((l) => l.trim())
    const headerCells = lines.length ? parseCsvLine(lines.shift()!) : []
    headers = headerCells.map((h) => h.trim().toLowerCase().split('/')[0])
    rows = lines.map((l) => parseCsvLine(l))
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

const FORMULA_TRIGGER_CHARS = new Set(['=', '+', '-', '@', '\t', '\r'])

export function safeSpreadsheetCell(val: unknown): string | number {
  if (val === null || val === undefined) return ''
  if (typeof val === 'number') return Number.isFinite(val) ? val : ''
  const str = String(val)
  if (str.length > 0 && FORMULA_TRIGGER_CHARS.has(str[0])) {
    return `'${str}`
  }
  return str
}

export interface ExportColumn<Row> {
  header: string
  value: (row: Row) => unknown
}

export async function exportToExcel<Row>(
  fileName: string,
  columns: ExportColumn<Row>[],
  rows: Row[],
  sheetName = 'Sheet1',
): Promise<void> {
  const XLSX = await import('xlsx')
  const header = columns.map((c) => safeSpreadsheetCell(c.header))
  const body = rows.map((r) => columns.map((c) => safeSpreadsheetCell(c.value(r))))
  const ws = XLSX.utils.aoa_to_sheet([header, ...body])
  const wb = XLSX.utils.book_new()
  XLSX.utils.book_append_sheet(wb, ws, sheetName)
  const buf = XLSX.write(wb, { bookType: 'xlsx', type: 'array' })
  const blob = new Blob([buf], { type: 'application/octet-stream' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = fileName.endsWith('.xlsx') ? fileName : `${fileName}.xlsx`
  a.click()
  URL.revokeObjectURL(url)
}

