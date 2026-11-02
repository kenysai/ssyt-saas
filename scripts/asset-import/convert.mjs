#!/usr/bin/env node
// 固资盘点表（.xls）→ 资产导入 staging 清单
// 用法：node scripts/asset-import/convert.mjs <源文件.xls> <员工导出.tsv> <输出目录>
//
// 员工导出：
//   docker exec -i dgt-postgres psql -U dgt -d dgt_saas -At -F $'\t' -c "
//     WITH RECURSIVE tree AS (
//       SELECT id, parent_id, name, id AS root_id FROM departments WHERE parent_id IS NULL AND deleted_at IS NULL
//       UNION ALL
//       SELECT d.id, d.parent_id, d.name, t.root_id FROM departments d JOIN tree t ON d.parent_id = t.id WHERE d.deleted_at IS NULL
//     )
//     SELECT e.name, e.employee_no, e.status, coalesce(e.base_city,''), coalesce(d.name,''), coalesce(rt.name,'')
//     FROM employees e LEFT JOIN departments d ON d.id = e.main_department_id
//     LEFT JOIN tree t ON t.id = d.id LEFT JOIN departments rt ON rt.id = t.root_id
//     WHERE e.deleted_at IS NULL ORDER BY e.name;" > /tmp/employees.tsv
//
// 输出：staging_company.csv / staging_external.csv / issues.csv / unmatched_holders.csv / summary.md

import fs from 'node:fs'
import path from 'node:path'
import { createRequire } from 'node:module'

const require = createRequire(new URL('../../frontend/', import.meta.url))
const XLSX = require('xlsx')

const [src, empPath, outDir] = process.argv.slice(2)
if (!src || !empPath || !outDir) {
  console.error('用法: node scripts/asset-import/convert.mjs <源文件.xls> <员工.tsv> <输出目录>')
  process.exit(1)
}

const SHEET = {
  S1: '在册员工资产盘点表（含滴滴资产）-无锡',
  S2: '固定资产汇总表-公司内部-无锡',
  S3: '新采固资明细（无锡）',
  S4: '待报废明细',
  S5: '供应商员工资产盘点表（含滴滴资产）',
  S6: '电子设备登记表',
}

const norm = (v) =>
  String(v ?? '')
    .replace(/[\u00a0\u3000\ufeff]/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()

const cleanName = (v) => norm(v).replace(/^[\s*]+|[\s*]+$/g, '')

// ---------- 员工库 ----------
const employees = new Map() // name -> [{ no, bu, dept, status }]
for (const line of fs.readFileSync(empPath, 'utf8').split('\n')) {
  if (!line.trim()) continue
  const [name, no, status, , dept, bu] = line.split('\t')
  if (!name) continue
  if (!employees.has(name)) employees.set(name, [])
  employees.get(name).push({ no: no || '', bu: bu || '', dept: dept || '', status: status || '' })
}

/** @returns {{match:'unique'|'ambiguous'|'missing', emp?:object}} */
function matchPerson(name) {
  const list = employees.get(cleanName(name))
  if (!list || !list.length) return { match: 'missing' }
  if (list.length > 1) return { match: 'ambiguous' }
  return { match: 'unique', emp: list[0] }
}

// ---------- 字段推断 ----------
function suggestCode(code, person) {
  const tail = code.slice(-4)
  const hit = [...s2ByCode.values()].find((t) => t.asset_no.slice(-4) === tail && t.holder && cleanName(t.holder) === person)
  return hit ? hit.asset_no : ''
}

const personLike = (s) => !!s && !/客户提供|滴滴|蚂蚁|已回寄|已归还|^徐州$|^西安$|^杭州$|^北京$|^上海$|待定|无$/.test(s)

function assetType(name, model = '') {
  const s = `${name} ${model}`
  if (/显示器|LCD/i.test(s)) return 'monitor'
  if (/迷你电脑|主机|mini pc/i.test(s)) return 'desktop'
  if (/笔记本|thinkpad|mac|小新|redmibook|matebook|电脑/i.test(s)) return 'laptop'
  if (/手机|iphone|pixel|galaxy|红米|荣耀|华为|oppo|vivo|moto|infinix|realme/i.test(s)) return 'phone'
  if (/ipad|平板|pad/i.test(s)) return 'tablet'
  if (/pos|打印机|钱箱|kds|reader|扫码/i.test(s)) return 'peripheral'
  return 'other'
}

const BRANDS = ['AOC', 'Dell', 'Thinkpad', 'ThinkPad', 'Mac', '苹果', '联想', '华为', '小米', '红米', '海信', 'Philips', 'PHILIPS', '三星', 'Galaxy', 'iPhone', 'OPPO', 'vivo', 'moto', 'realme', 'HONOR', '荣耀', '华硕', 'ASUS', '商米', '飞利浦']
function brandOf(...vals) {
  const s = vals.join(' ')
  for (const b of BRANDS) if (s.toLowerCase().includes(b.toLowerCase())) return b === 'ThinkPad' ? 'Thinkpad' : b
  return ''
}

function toDate(v) {
  if (v === '' || v == null) return ''
  if (typeof v === 'number' && v > 10000) {
    const d = XLSX.SSF.parse_date_code(v)
    if (!d) return ''
    return `${d.y}-${String(d.m).padStart(2, '0')}-${String(d.d).padStart(2, '0')}`
  }
  const s = norm(v)
  if (/^\d{5}$/.test(s)) return toDate(Number(s))
  if (/^\d{4}[-/.]\d{1,2}[-/.]\d{1,2}$/.test(s)) {
    const [y, m, d] = s.split(/[-/.]/).map(Number)
    return `${y}-${String(m).padStart(2, '0')}-${String(d).padStart(2, '0')}`
  }
  return s
}

const toNum = (v) => {
  const s = norm(v).replace(/[,，元]/g, '')
  if (!s) return ''
  const n = Number(s)
  return Number.isFinite(n) ? String(n) : s
}

const CODE_RE = /SSYT-[A-Za-z0-9-]+/g
function codesIn(text) {
  return [...norm(text).matchAll(CODE_RE)].map((m) => m[0])
}

function guessLocation(notes) {
  const m = norm(notes).match(/杭州|西安|徐州|上海|北京|深圳|广州|无锡/)
  return m ? m[0] : '无锡'
}

const LOCATION_PREFIX = /^(西安|杭州|徐州|上海|北京|无锡|深圳|广州|南京)/
const NON_PERSON = /^(已回寄|已归还|客户提供|杭州|监控|快递|无|待|暂无)|总$/
const BU_ALIAS = { BU服务: 'BU-服务' }
const normBU = (v) => BU_ALIAS[norm(v)] || norm(v)

// ---------- 输出容器 ----------
const staging = []
const issues = []
const holders = new Map() // name -> { sheets:Set, bus:Set, assets:[], classification }

function addIssue(severity, category, sheet, row, assetNo, holder, detail, action) {
  issues.push({ severity, category, source_sheet: sheet, source_row: row, asset_no: assetNo, holder, detail, suggested_action: action })
}

function addHolder(name, sheet, bu, assetLabel, classification = '') {
  const key = cleanName(name)
  if (!key) return
  if (!holders.has(key)) holders.set(key, { name: key, sheets: new Set(), bus: new Set(), assets: [], classification: '' })
  const h = holders.get(key)
  h.sheets.add(sheet)
  if (bu) h.bus.add(bu)
  if (assetLabel) h.assets.push(assetLabel)
  if (classification) h.classification = classification
}

function pushAsset(a) {
  staging.push({
    source_sheet: a.source_sheet,
    source_row: a.source_row,
    asset_no: a.asset_no || '',
    name: a.name || '',
    asset_type: a.asset_type || 'other',
    brand: a.brand || '',
    model: a.model || '',
    serial_number: a.serial_number || '',
    quantity: a.quantity || '1',
    purchase_date: a.purchase_date || '',
    purchase_price: a.purchase_price || '',
    purchase_channel: a.purchase_channel || '',
    department: a.department || '',
    location: a.location || '',
    status: a.status || 'in_stock',
    ownership: a.ownership || 'company',
    assignee_name: a.assignee_name || '',
    assignee_employee_no: a.assignee_employee_no || '',
    assignee_match: a.assignee_match || '',
    holder_name: a.holder_name || '',
    notes: a.notes || '',
    needs_review: a.needs_review ? '1' : '',
  })
}

/** 统一解析使用人：唯一命中→assignee；否则→holder_name（外部持有人） */
function resolveHolder(rawName, sheet, row, bu, assetLabel) {
  const raw = cleanName(rawName)
  if (!raw) return {}

  // 组合写法：「宁琪琪/谷雨婷」「浦忆宁-吴利丽」→ 不自动猜，保留原文
  if (/[\/／、]|(?<!\d)-(?!\d)/.test(raw)) {
    addHolder(raw, sheet, bu, assetLabel, '组合写法')
    const parts = raw.split(/[\/／、-]/).map((x) => cleanName(x))
    addIssue('warn', '使用人组合写法', sheet, row, assetLabel, raw, `无法确定唯一持有人：${parts.join(' / ')}`, '拆分为两条记录或指定实际使用人')
    return { assignee_match: 'ambiguous', holder_name: raw, department: bu }
  }

  // 「西安张颖」→ 去掉地点前缀再匹配
  const name = LOCATION_PREFIX.test(raw) && raw.length > 3 ? raw.replace(LOCATION_PREFIX, '') : raw
  const r = matchPerson(name)
  if (r.match === 'unique') {
    return { assignee_name: name, assignee_employee_no: r.emp.no, assignee_match: 'unique', holder_name: '', department: r.emp.bu || bu }
  }
  addHolder(name, sheet, bu, assetLabel)
  if (r.match === 'ambiguous') {
    addIssue('warn', '使用人重名', sheet, row, assetLabel, name, `员工库有 ${employees.get(name).length} 条同名记录：${employees.get(name).map((e) => e.no + '/' + (e.bu || '无BU')).join('、')}`, '指定 employee_no')
    return { assignee_match: 'ambiguous', holder_name: name, department: bu }
  }
  return { assignee_match: 'missing', holder_name: name, department: bu }
}

// ---------- 读工作簿 ----------
const wb = XLSX.readFile(src)
const read = (name) => {
  const ws = wb.Sheets[name]
  if (!ws) throw new Error(`找不到工作表: ${name}`)
  return XLSX.utils.sheet_to_json(ws, { header: 1, raw: true, defval: '' })
}
const at = (r, i) => (r && r[i] != null ? r[i] : '')

// ================= S2：公司自有主台账 =================
const s2 = read(SHEET.S2)
const s2Rows = []
const s2ByCode = new Map()
const s2Uncoded = []
const s2AmountDate = new Set()

for (let i = 3; i < s2.length; i++) {
  const r = s2[i]
  const code = norm(at(r, 1))
  const name = norm(at(r, 2))
  if (!name && !code) continue
  if (!name && /闲置|在用/.test(norm(at(r, 8)))) continue // 重复表头
  if (!name) continue

  let assetNo = code
  let needsReview = false
  if (/^(无编号|徐州寄回)$/.test(code)) {
    assetNo = ''
    addIssue('warn', '编号缺失', SHEET.S2, i + 1, name, norm(at(r, 7)), `编号列填的是「${code}」`, '导入时生成新编号')
    needsReview = true
  } else if (code && !code.startsWith('SSYT')) {
    assetNo = ''
    addIssue('warn', '编号无效', SHEET.S2, i + 1, name, norm(at(r, 7)), `编号列内容不是资产编号：「${code}」`, '确认后导入时生成新编号')
    needsReview = true
  } else if (code && s2ByCode.has(code)) {
    needsReview = true
    addIssue('blocker', '编号重复', SHEET.S2, i + 1, code, norm(at(r, 7)), `与第 ${s2ByCode.get(code).row} 行重复（${s2ByCode.get(code).holder}）`, '确认唯一持有人后保留一行')
  }

  const holderRaw = norm(at(r, 7))
  const statusRaw = norm(at(r, 8))
  let status = 'in_stock'
  let location = guessLocation(norm(at(r, 10)))
  if (statusRaw === '在用') status = 'assigned'
  else if (statusRaw === '闲置') status = 'in_stock'
  else if (statusRaw === '徐州') {
    status = 'assigned'
    location = '徐州'
    addIssue('info', '状态列为地点', SHEET.S2, i + 1, code, holderRaw, '使用状态列填的是「徐州」', '按「在用」导入，地点=徐州')
  } else if (statusRaw) {
    addIssue('warn', '状态异常', SHEET.S2, i + 1, code, holderRaw, `未知状态「${statusRaw}」`, '人工确认')
  }
  if (status === 'assigned' && !holderRaw) {
    addIssue('warn', '使用人为空', SHEET.S2, i + 1, code, '', '在用但没有使用人', '确认持有人')
  }

  const idr = resolveHolder(holderRaw, SHEET.S2, i + 1, '', name)
  const row = {
    row: i + 1,
    holder: holderRaw,
    asset_no: assetNo,
    name,
    asset_type: assetType(name, norm(at(r, 3))),
    brand: brandOf(name, at(r, 3)),
    model: norm(at(r, 3)),
    serial_number: '',
    quantity: toNum(at(r, 4)) || '1',
    purchase_date: toDate(at(r, 6)),
    purchase_price: toNum(at(r, 5)),
    purchase_channel: norm(at(r, 9)),
    department: idr.department || (assetNo.match(/^SSYT-(BU\d+)/) || [])[1] || '',
    location,
    status,
    ownership: 'company',
    ...idr,
    notes: norm(at(r, 10)),
    needs_review: needsReview,
  }
  const amount = row.purchase_price
  const date = row.purchase_date
  if (amount && date) s2AmountDate.add(`${amount}|${date}`)
  if (amount && !date) addIssue('info', '日期缺失', SHEET.S2, i + 1, code, holderRaw, `金额 ${amount} 但没有购入日期`, '可从新采明细补')
  if (!amount) addIssue('info', '金额缺失', SHEET.S2, i + 1, code, holderRaw, '没有金额', '可从新采明细补')

  s2Rows.push(row)
  if (assetNo) s2ByCode.set(assetNo, row)
  else s2Uncoded.push(row)
  pushAsset({ ...row, source_sheet: SHEET.S2, source_row: i + 1 })
}

// ================= S3：采购明细 =================
const s3 = read(SHEET.S3)
const s6 = read(SHEET.S6)
const s6Rows = []
const s6PhoneKeys = new Set()
for (let i = 2; i < s6.length; i++) {
  const r = s6[i]
  if (!norm(at(r, 2)) && !norm(at(r, 3))) continue
  const model = norm(at(r, 3))
  const holder = norm(at(r, 9))
  s6Rows.push({ i, r, type: norm(at(r, 2)), model, holder, serial: norm(at(r, 4)) })
  const acc = norm(at(r, 4))
  if (/手机|测试机|平板/.test(norm(at(r, 2))) && !/滴滴|蚂蚁|客户/.test(acc)) {
    s6PhoneKeys.add(`${cleanName(holder)}|${model.toLowerCase().replace(/\s+/g, '')}`)
  }
}

const s2Codes = new Set(s2Rows.map((r) => r.asset_no).filter(Boolean))
for (let i = 2; i < s3.length; i++) {
  const r = s3[i]
  const name = norm(at(r, 1))
  if (!name) continue
  const type = assetType(name, norm(at(r, 3)))
  const notes = norm(at(r, 10))
  const codeInNote = codesIn(notes).find((c) => s2Codes.has(c))
  const amount = toNum(at(r, 7))
  const date = toDate(at(r, 8))
  const holder = norm(at(r, 6))
  const key = `${amount}|${date}`

  if (codeInNote) {
    addIssue('info', '采购已在汇总表', SHEET.S3, i + 1, codeInNote, holder, `备注里的编号 ${codeInNote} 已存在`, '不重复导入')
    continue
  }
  if (amount && date && s2AmountDate.has(key)) {
    addIssue('info', '采购已在汇总表', SHEET.S3, i + 1, '', holder, `金额+日期（${key}）与汇总表一致`, '不重复导入')
    continue
  }
  if (type === 'phone' || type === 'tablet' || /测试机/.test(name)) {
    const hit = s6Rows.find((x) => cleanName(x.holder) === cleanName(holder) && x.model.toLowerCase().replace(/\s+/g, '') === norm(at(r, 3)).toLowerCase().replace(/\s+/g, ''))
    addIssue('info', '手机采购记录', SHEET.S3, i + 1, '', holder, `手机/平板以电子设备登记表为准${hit ? `（S6 第 ${hit.i + 1} 行）` : '，S6 未精确匹配到同型号，请人工确认'}`, '不单独导入')
    continue
  }
  if (['微波炉', '冰箱', '净化器'].some((k) => name.includes(k))) {
    pushAsset({
      source_sheet: SHEET.S3,
      source_row: i + 1,
      name,
      asset_type: 'other',
      model: norm(at(r, 3)),
      brand: brandOf(name),
      quantity: toNum(at(r, 2)) || '1',
      purchase_date: date,
      purchase_price: amount,
      purchase_channel: norm(at(r, 9)),
      location: guessLocation(notes),
      status: 'in_stock',
      ownership: 'company',
      notes: `申请人：${norm(at(r, 5))}${notes ? '；' + notes : ''}`,
    })
    continue
  }
  addIssue('warn', '采购疑似重复', SHEET.S3, i + 1, '', holder, `${name} ${norm(at(r, 3))} 金额 ${amount || '-'} 日期 ${date || '-'}，汇总表中未精确匹配`, '与汇总表人工核对，确认是新资产再导入')
}
void s3

// ================= S4：待报废 =================
const s4 = read(SHEET.S4)
for (let i = 1; i < s4.length; i++) {
  const r = s4[i]
  const name = norm(at(r, 2))
  if (!name) continue
  const code = norm(at(r, 1))
  const reason = norm(at(r, 6))
  const prev = (reason.match(/原(.+?)使用/) || [])[1] || ''
  if (!code) addIssue('warn', '编号缺失', SHEET.S4, i + 1, name, prev, '待报废资产没有编号', '导入时生成新编号')
  pushAsset({
    source_sheet: SHEET.S4,
    source_row: i + 1,
    asset_no: code,
    name,
    asset_type: assetType(name, norm(at(r, 3))),
    brand: brandOf(norm(at(r, 3))),
    model: norm(at(r, 3)),
    quantity: toNum(at(r, 4)) || '1',
    status: 'pending_retire',
    ownership: 'company',
    holder_name: '',
    notes: reason,
  })
}

// ================= S6：手机 / 门店设备 =================
for (const { i, r, type, model, holder, serial } of s6Rows) {
  const prev = norm(at(r, 10))
  const source = norm(at(r, 11))
  const rawSerial = serial
  let ownership = 'company'
  let serialNumber = rawSerial
  if (/滴滴/.test(rawSerial) || /滴滴/.test(prev)) {
    ownership = 'didi'
    serialNumber = ''
  } else if (/蚂蚁/.test(rawSerial)) {
    ownership = 'client'
    serialNumber = ''
  } else if (/客户提供/.test(prev)) {
    ownership = 'client'
  }
  if (norm(at(r, 1)) === '' ) addIssue('warn', '部门缺失', SHEET.S6, i + 1, '', holder, '没有部门', '按使用人 BU 补')

  let status = 'assigned'
  let returned = false
  if (/已回寄|已归还/.test(holder)) {
    status = 'retired'
    returned = true
    addIssue('info', '已回寄', SHEET.S6, i + 1, '', cleanName(prev), `设备${holder}`, '按已出库导入，备注写明回寄')
  }
  const idr = returned ? {} : resolveHolder(holder, SHEET.S6, i + 1, normBU(at(r, 1)), `${type} ${model}`)

  // 使用人写成组合或备注的情况
  if (idr.assignee_match !== 'unique' && /[\/／]|提供|回寄/.test(cleanName(holder)) && !returned) {
    addIssue('warn', '使用人非标准人名', SHEET.S6, i + 1, '', holder, '使用人单元格是组合/备注文本', '拆分为实际持有人')
  }

  const noteParts = []
  if (personLike(prev)) noteParts.push(`原使用人：${prev}`)
  else if (prev) noteParts.push(`备注：${prev}`)
  if (source) noteParts.push(`汇总来源：${source}`)
  if (/滴滴|蚂蚁/.test(rawSerial)) noteParts.push(`设备提供方：${rawSerial}`)

  pushAsset({
    source_sheet: SHEET.S6,
    source_row: i + 1,
    name: type,
    asset_type: assetType(type, model),
    brand: brandOf(model),
    model,
    serial_number: serialNumber,
    quantity: toNum(at(r, 5)) || '1',
    purchase_date: toDate(at(r, 6)),
    purchase_price: toNum(at(r, 7)),
    purchase_channel: norm(at(r, 8)),
    department: idr.department || normBU(at(r, 1)),
    location: (prev.match(/徐州|西安|杭州/) || [''])[0],
    status,
    ownership,
    ...idr,
    notes: noteParts.join('；'),
  })
}

// ================= S1：在册员工（滴滴设备 + 交叉校验） =================
// 2026-11-02 已确认：重复编号以汇总表（S2）为准，S1 的这些行作废
const CODE_OWNER_FIXED = { 'SSYT-BU1-PC-0037': '申鑫', 'SSYT-BU1-LCD-0039': '陈颖' }

const s1 = read(SHEET.S1)
const s1Seen = new Map()
for (let i = 2; i < s1.length; i++) {
  const r = s1[i]
  const person = cleanName(at(r, 2))
  if (!person) continue
  const bu = normBU(at(r, 1))
  const base = norm(at(r, 3))
  const slots = []
  for (let k = 0; k < 4; k++) slots.push({ name: norm(at(r, 4 + k * 2)), code: norm(at(r, 5 + k * 2)) })

  const label = slots.filter((s) => s.name || s.code).map((s) => s.name || s.code).join(' / ')
  const pr = matchPerson(person)
  if (pr.match !== 'unique') addHolder(person, SHEET.S1, bu, label)

  for (const s of slots) {
    if (!s.name && !s.code) continue
    if (s.code.startsWith('SSYT')) {
      if (s1Seen.has(s.code) && s1Seen.get(s.code) !== person) {
        const fixed = CODE_OWNER_FIXED[s.code]
        addIssue(
          fixed ? 'info' : 'blocker',
          '盘点表编号重复',
          SHEET.S1, i + 1, s.code, person,
          `同一编号也出现在 ${s1Seen.get(s.code)} 名下`,
          fixed ? `已确认以汇总表为准：${fixed}，盘点表这一行作废` : '两人对质后保留一行'
        )
      }
      s1Seen.set(s.code, person)
      const target = s2ByCode.get(s.code)
      if (!target) {
        const guess = suggestCode(s.code, person)
        const hint = guess ? `同使用人在汇总表使用的是 ${guess}，可能是编号写错` : /-\d{4,}$/.test(s.code) ? '编号位数异常（可能多打了数字）' : '确认编号是否正确/是否为新增资产'
        addIssue('warn', '编号在汇总表不存在', SHEET.S1, i + 1, s.code, person, `盘点表编号 ${s.code} 在汇总表中找不到`, hint)
      } else if (target.holder && cleanName(target.holder) !== person) {
        const fixed = CODE_OWNER_FIXED[s.code]
        addIssue(
          fixed ? 'info' : 'warn',
          '使用人冲突',
          SHEET.S1, i + 1, s.code, person,
          `盘点表使用人 ${person}，汇总表使用人 ${target.holder}`,
          fixed ? `已确认以汇总表为准：${fixed}` : '以汇总表为准，确认是否换过人'
        )
      }
      continue
    }
    if (s.code && !s.code.startsWith('SSYT')) {
      addIssue('warn', '编号列不是编号', SHEET.S1, i + 1, s.name, person, `编号列内容：「${s.code}」`, '补编号或忽略')
    }
    // 无编号：滴滴设备直接建；公司设备尝试与汇总表无编号行匹配
    const isDidi = /滴滴/.test(s.name)
    if (isDidi) {
      const idr = resolveHolder(person, SHEET.S1, i + 1, bu, `${s.name}（滴滴）`)
      pushAsset({
        source_sheet: SHEET.S1,
        source_row: i + 1,
        name: '笔记本电脑',
        asset_type: 'laptop',
        brand: '滴滴',
        model: s.name,
        status: 'assigned',
        ownership: 'didi',
        location: base,
        ...idr,
        department: idr.department || bu,
        notes: '滴滴提供设备，盘点表未登记编号',
      })
    } else if (s.name) {
      const family = assetType(s.name, '')
      const candidates = s2Uncoded.filter((x) => cleanName(x.holder) === person && x.asset_type === family)
      if (candidates.length) {
        addIssue('info', '无编号公司资产已在汇总表', SHEET.S1, i + 1, '', person, `${s.name} 对应汇总表无编号行（第 ${candidates[0].row} 行）`, '不重复导入')
      } else {
        addIssue('warn', '无编号公司资产未匹配', SHEET.S1, i + 1, '', person, `${s.name}（${base || '无 BASE 地'}）在汇总表找不到对应记录`, '确认是否新资产，补进汇总表后导入')
      }
    }
  }
}

// ================= S5：供应商员工 =================
const s5 = read(SHEET.S5)
for (let i = 2; i < s5.length; i++) {
  const r = s5[i]
  const person = cleanName(at(r, 2))
  if (!person) continue
  const bu = normBU(at(r, 1))
  const slots = []
  for (let k = 0; k < 3; k++) slots.push({ name: norm(at(r, 3 + k * 2)), code: norm(at(r, 4 + k * 2)) })

  const pr = matchPerson(person)
  if (pr.match !== 'unique') addHolder(person, SHEET.S5, bu, slots.map((s) => s.name).filter(Boolean).join(' / '))

  for (const s of slots) {
    if (!s.name) continue
    if (s.code.startsWith('SSYT')) {
      const target = s2ByCode.get(s.code)
      if (!target) addIssue('warn', '编号在汇总表不存在', SHEET.S5, i + 1, s.code, person, '供应商盘点表编号不在汇总表', '确认')
      else if (target.holder && cleanName(target.holder) !== person) {
        addIssue('warn', '使用人冲突', SHEET.S5, i + 1, s.code, person, `供应商表使用人 ${person}，汇总表 ${target.holder}`, '确认')
      }
      continue // 公司显示器：已在汇总表，不重复建
    }
    const isDidi = /滴滴/.test(s.name)
    const supplierDevice = /XSQ/.test(s.name)
    if (!isDidi && !supplierDevice) {
      // AOC/DELL 显示器没有编号：多半是汇总表里的无编号公司资产
      const cand = /显示器/.test(s.name) && s2Uncoded.find((x) => cleanName(x.holder) === person && x.asset_type === 'monitor')
      if (cand) {
        addIssue('info', '无编号公司资产已在汇总表', SHEET.S5, i + 1, '', person, `${s.name} 对应汇总表无编号行（第 ${cand.row} 行）`, '不重复导入')
      } else {
        addIssue('warn', '无编号公司资产未匹配', SHEET.S5, i + 1, '', person, `${s.name} 在汇总表找不到对应记录`, '确认是否新资产')
      }
      continue
    }
    const idr = resolveHolder(person, SHEET.S5, i + 1, bu, `${s.name}（${isDidi ? '滴滴' : '供应商'}）`)
    pushAsset({
      source_sheet: SHEET.S5,
      source_row: i + 1,
      name: isDidi ? '笔记本电脑' : '显示器',
      asset_type: isDidi ? 'laptop' : 'monitor',
      brand: isDidi ? '滴滴' : /PHILIPS/i.test(s.code) ? 'PHILIPS' : '',
      model: s.name,
      status: 'assigned',
      ownership: isDidi ? 'didi' : 'supplier',
      department: bu,
      ...idr,
      notes: `${isDidi ? '滴滴提供' : '供应商提供'}设备，供应商员工持有`,
    })
  }
}

// ================= 输出 =================
fs.mkdirSync(outDir, { recursive: true })
const BOM = '\ufeff'
function csv(rows, columns) {
  const esc = (v) => {
    const s = String(v ?? '')
    return /[",\n]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s
  }
  return BOM + [columns.join(','), ...rows.map((r) => columns.map((c) => esc(r[c])).join(','))].join('\n') + '\n'
}

const ASSET_COLS = [
  'source_sheet', 'source_row', 'asset_no', 'name', 'asset_type', 'brand', 'model', 'serial_number',
  'quantity', 'purchase_date', 'purchase_price', 'purchase_channel', 'department', 'location',
  'status', 'ownership', 'assignee_name', 'assignee_employee_no', 'assignee_match', 'holder_name', 'notes', 'needs_review',
]

const company = staging.filter((a) => a.ownership === 'company')
const external = staging.filter((a) => a.ownership !== 'company')

// 同编号只保留一行可选：全部保留，issues 里标 blocker
fs.writeFileSync(path.join(outDir, 'staging_company.csv'), csv(company, ASSET_COLS))
fs.writeFileSync(path.join(outDir, 'staging_external.csv'), csv(external, ASSET_COLS))
fs.writeFileSync(
  path.join(outDir, 'issues.csv'),
  csv(issues, ['severity', 'category', 'source_sheet', 'source_row', 'asset_no', 'holder', 'detail', 'suggested_action']),
)

// 未匹配持有人
const supplierNames = new Set([...holders.keys()].filter((n) => holders.get(n).sheets.has(SHEET.S5)))
const holderRows = [...holders.values()].map((h) => {
  if (h.classification === '组合写法') h.classification = '组合写法（需拆分）'
  else if (supplierNames.has(h.name)) h.classification = '供应商员工'
  else if (NON_PERSON.test(h.name)) h.classification = '非人名/备注'
  else if (employees.has(h.name)) h.classification = '员工重名'
  else h.classification = '未入系统（徐州/异地/已离职）'
  return {
    holder: h.name,
    classification: h.classification,
    sheets: [...h.sheets].join(' / '),
    bus: [...h.bus].join(' / '),
    asset_count: String(h.assets.length),
    assets: [...new Set(h.assets)].join('；'),
    suggested_action:
      h.classification === '供应商员工' ? '作为外部持有人（holder_name），不建员工'
      : h.classification === '非人名/备注' ? '按备注处理，不建持有人'
      : h.classification === '员工重名' ? '按 employee_no 指定具体员工'
      : h.classification === '组合写法（需拆分）' ? '拆成两条使用人记录'
      : '确认是否补录员工库，补录后按 employee_no 关联',
  }
})
holderRows.sort((a, b) => a.classification.localeCompare(b.classification) || Number(b.asset_count) - Number(a.asset_count))
fs.writeFileSync(path.join(outDir, 'unmatched_holders.csv'), csv(holderRows, ['holder', 'classification', 'sheets', 'bus', 'asset_count', 'assets', 'suggested_action']))

// 汇总
const count = (arr, fn) => {
  const m = new Map()
  for (const x of arr) m.set(fn(x), (m.get(fn(x)) || 0) + 1)
  return [...m.entries()].sort((a, b) => b[1] - a[1])
}
const md = []
md.push('# 固资盘点表清洗结果（2026-10）')
md.push('')
md.push(`- 源文件：\`${path.basename(src)}\``)
md.push(`- 生成时间：${new Date().toISOString().slice(0, 10)}`)
md.push('')
md.push('## 入 staging 的资产')
md.push('')
md.push('| 归属 | 数量 |')
md.push('|---|---:|')
md.push(`| 公司自有 | ${company.length} |`)
md.push(`| 滴滴 | ${external.filter((a) => a.ownership === 'didi').length} |`)
md.push(`| 客户（蚂蚁/客户提供） | ${external.filter((a) => a.ownership === 'client').length} |`)
md.push(`| 供应商 | ${external.filter((a) => a.ownership === 'supplier').length} |`)
md.push(`| **合计** | **${staging.length}** |`)
md.push('')
md.push('## 按来源表')
md.push('')
md.push('| 来源表 | 入 staging |')
md.push('|---|---:|')
for (const [k, v] of count(staging, (a) => a.source_sheet)) md.push(`| ${k} | ${v} |`)
md.push('')
md.push('## 按状态 / 类型')
md.push('')
md.push('| 状态 | 数量 |')
md.push('|---|---:|')
for (const [k, v] of count(staging, (a) => a.status)) md.push(`| ${k} | ${v} |`)
md.push('')
md.push('| 类型 | 数量 |')
md.push('|---|---:|')
for (const [k, v] of count(staging, (a) => a.asset_type)) md.push(`| ${k} | ${v} |`)
md.push('')
md.push('## 人员匹配')
md.push('')
md.push('| 匹配结果 | 数量 |')
md.push('|---|---:|')
for (const [k, v] of count(staging, (a) => a.assignee_match || 'no-holder')) {
  const label = k === 'unique' ? '唯一匹配员工' : k === 'missing' ? '未匹配（记 holder_name）' : k === 'ambiguous' ? '重名/组合（记 holder_name）' : '无使用人（在库/待报废/回寄）'
  md.push(`| ${label} | ${v} |`)
}
md.push('')
md.push('## 未匹配持有人')
md.push('')
md.push(`共 ${holderRows.length} 人 / ${holderRows.reduce((s, x) => s + Number(x.asset_count), 0)} 条资产记录，明细见 \`unmatched_holders.csv\`。`)
md.push('')
md.push('| 分类 | 人数 |')
md.push('|---|---:|')
for (const [k, v] of count(holderRows, (x) => x.classification)) md.push(`| ${k} | ${v} |`)
md.push('')
md.push('## 待确认问题')
md.push('')
md.push('| 级别 | 分类 | 条数 |')
md.push('|---|---|---:|')
for (const [k, v] of count(issues, (x) => `${x.severity}|${x.category}`)) {
  const [sev, cat] = k.split('|')
  md.push(`| ${sev} | ${cat} | ${v} |`)
}
md.push('')
md.push(issues.some((x) => x.severity === 'blocker') ? '完整明细见 `issues.csv`。blocker 行导入前必须处理。' : '完整明细见 `issues.csv`。当前没有 blocker 级问题。')
fs.writeFileSync(path.join(outDir, 'summary.md'), md.join('\n') + '\n')

console.log(`staging: ${staging.length}（company ${company.length} / external ${external.length}）`)
console.log(`issues: ${issues.length}`)
console.log(`unmatched holders: ${holderRows.length}`)
console.log(`输出目录: ${outDir}`)
