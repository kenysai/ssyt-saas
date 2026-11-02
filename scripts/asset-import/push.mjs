#!/usr/bin/env node
// Push a staged asset inventory into the asset API.
//
//   node scripts/asset-import/push.mjs --dry-run          # build the payload, send nothing
//   ASSET_TOKEN=mock-dev-token node scripts/asset-import/push.mjs
//
// Options
//   --period=2026-10     the folder under doc/asset-import (default: latest)
//   --batch=100          rows per request
//   --url=...            API base (default $ASSET_API or http://localhost:8080)
//   --dry-run            print what would be sent and stop
//
// The rows come from staging_company.csv and staging_external.csv (see convert.mjs). Columns the API does not know
// (source_sheet, source_row, assignee_match, needs_review) are dropped; department is sent as department_name.
// Import is NOT idempotent for rows without an asset_no: a second run creates them again.
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const HERE = path.dirname(fileURLToPath(import.meta.url))
const REPO = path.resolve(HERE, '../..')

const args = process.argv.slice(2)
const flag = (name) => args.find((a) => a === `--${name}` || a.startsWith(`--${name}=`))
const opt = (name, fallback) => {
  const hit = flag(name)
  if (!hit) return fallback
  return hit.includes('=') ? hit.split('=').slice(1).join('=') : true
}

const dryRun = !!flag('dry-run')
const overwrite = !!flag('overwrite')
const batchSize = Number(opt('batch', 100))
// --file=doc/.../pending_decisions.csv pushes one table instead of the two staging files (a re-import of the form
// "fill the gap columns, keep the rest" — it needs --overwrite so the asset_no matches update in place).
const file = opt('file', null)
const base = String(opt('url', process.env.ASSET_API || 'http://localhost:8080')).replace(/\/$/, '')
const token = process.env.ASSET_TOKEN || 'mock-dev-token'

const period = String(opt('period', latestPeriod()))
function latestPeriod() {
  const root = path.join(REPO, 'doc/asset-import')
  return fs.readdirSync(root).filter((d) => fs.statSync(path.join(root, d)).isDirectory()).sort().pop()
}

const FIELDS = {
  asset_no: 'asset_no', name: 'name', serial_number: 'serial_number', asset_type: 'asset_type',
  brand: 'brand', model: 'model', purchase_date: 'purchase_date', purchase_price: 'purchase_price',
  purchase_channel: 'purchase_channel', location: 'location', status: 'status', ownership: 'ownership',
  assignee_employee_no: 'assignee_employee_no', assignee_name: 'assignee_name', holder_name: 'holder_name',
  notes: 'notes', quantity: 'quantity', department: 'department_name',
}
const NUMBER = new Set(['purchase_price', 'quantity'])

// A cell is quoted ("a,b", "" for a literal quote) when convert.mjs wrote a comma, a quote or a newline in it.
function splitCsv(text) {
  const rows = []
  let row = []
  let cell = ''
  let quoted = false
  for (let i = 0; i < text.length; i++) {
    const ch = text[i]
    if (quoted) {
      if (ch !== '"') cell += ch
      else if (text[i + 1] === '"') cell += text[++i]
      else quoted = false
    } else if (ch === '"') quoted = true
    else if (ch === ',') { row.push(cell); cell = '' }
    else if (ch === '\n') { row.push(cell); rows.push(row); row = []; cell = '' }
    else if (ch !== '\r') cell += ch
  }
  if (cell !== '' || row.length) { row.push(cell); rows.push(row) }
  return rows.filter((r) => r.length > 1)
}

function readCsv(file) {
  const text = fs.readFileSync(file, 'utf8').replace(/^\uFEFF/, '')
  const [head, ...lines] = splitCsv(text)
  const headers = head
  return lines.map((cells) => {
    const raw = Object.fromEntries(headers.map((h, i) => [h, cells[i] ?? '']))
    const row = {}
    for (const [from, to] of Object.entries(FIELDS)) {
      const value = raw[from]
      if (value === undefined || value === '') continue
      row[to] = NUMBER.has(to) ? Number(value) : value
    }
    return row
  })
}

const rows = file
  ? readCsv(path.resolve(REPO, String(file)))
  : ['staging_company.csv', 'staging_external.csv']
      .map((f) => path.join(REPO, 'doc/asset-import', period, f))
      .flatMap(readCsv)

const units = rows.reduce((n, r) => n + (r.quantity ?? 1), 0)
console.log(`${file ?? period}: ${rows.length} rows (${units} units), ${rows.filter((r) => !r.asset_no).length} without asset_no`)

if (dryRun) {
  console.log(JSON.stringify(rows.slice(0, 3), null, 2))
  const by = (key) => rows.reduce((acc, r) => ({ ...acc, [r[key] ?? '-']: (acc[r[key] ?? '-'] ?? 0) + 1 }), {})
  console.log('status', by('status'))
  console.log('ownership', by('ownership'))
  process.exit(0)
}

async function post(body) {
  const res = await fetch(`${base}/api/assets/import`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${token}` },
    body: JSON.stringify(body),
  })
  const text = await res.text()
  if (!res.ok) throw new Error(`${res.status} ${text}`)
  return JSON.parse(text).data
}

const totals = { created: 0, updated: 0, skipped: 0, errors: 0 }
for (let i = 0; i < rows.length; i += batchSize) {
  const batch = rows.slice(i, i + batchSize)
  const result = await post({ overwrite, rows: batch })
  for (const key of Object.keys(totals)) totals[key] += result[key]
  for (const row of result.rows) {
    if (row.action === 'error') console.error(`  ✗ ${row.asset_no || row.name}: ${row.error_code} ${row.error}`)
  }
  console.log(`batch ${i / batchSize + 1}: created ${result.created} updated ${result.updated} skipped ${result.skipped} errors ${result.errors}`)
}
console.log('total', totals)

const stats = await fetch(`${base}/api/assets/stats?ownership=all`, { headers: { Authorization: `Bearer ${token}` } })
if (stats.ok) {
  const { data } = await stats.json()
  console.log('assets by status', {
    in_stock: data.in_stock, assigned: data.assigned, under_repair: data.under_repair,
    pending_retire: data.pending_retire, retired: data.retired,
  })
  console.log('assets by type', Object.fromEntries(data.by_type.map((t) => [t.asset_type, t.count])))
}
if (totals.errors) process.exitCode = 1
