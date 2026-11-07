import { describe, expect, it } from 'vitest'
import * as XLSX from 'xlsx'
import zh from '../locales/zh.json'
import { parseCsvLine, parseTableFile, safeSpreadsheetCell } from './importFile'

describe('importFile utilities', () => {
  it('parseCsvLine handles RFC 4180 quoted commas and escaped double quotes', () => {
    expect(parseCsvLine('a,b,c')).toEqual(['a', 'b', 'c'])
    expect(parseCsvLine('"Shenzhen, China","Say ""Hello""",100')).toEqual([
      'Shenzhen, China',
      'Say "Hello"',
      '100',
    ])
    expect(parseCsvLine('emp1,"BU1, BU2",')).toEqual(['emp1', 'BU1, BU2', ''])
  })

  it('parseTableFile strips bilingual header suffixes after "/" and parses CSV rows', async () => {
    const csvContent = 'name/姓名(Name),address/地址(Address)\n张三,"北京市, 朝阳区"\n'
    const file = new File([csvContent], 'sample.csv', { type: 'text/csv' })
    const { headers, rows } = await parseTableFile(file)
    expect(headers).toEqual(['name', 'address'])
    expect(rows).toEqual([['张三', '北京市, 朝阳区']])
  })

  it('safeSpreadsheetCell neutralizes formula triggers and preserves numbers', () => {
    expect(safeSpreadsheetCell('=SUM(A1:A2)')).toBe("'=SUM(A1:A2)")
    expect(safeSpreadsheetCell('+cmd')).toBe("'+cmd")
    expect(safeSpreadsheetCell('-100')).toBe("'-100")
    expect(safeSpreadsheetCell('@evil')).toBe("'@evil")
    expect(safeSpreadsheetCell('\t=1')).toBe("'\t=1")
    expect(safeSpreadsheetCell('Normal text')).toBe('Normal text')
    expect(safeSpreadsheetCell(1234.5)).toBe(1234.5)
    expect(safeSpreadsheetCell(null)).toBe('')
    expect(safeSpreadsheetCell(undefined)).toBe('')
  })

  it('parseTableFile reads the bilingual headers of a downloaded xlsx template', async () => {
    const header = [
      'department_ids/部门id(Department IDs)',
      'primary_dept_id/主部门id(Primary Dept ID)',
      'Name/姓名(Name)',
    ]
    const ws = XLSX.utils.aoa_to_sheet([header, ['1|2', '1', '张三']])
    const wb = XLSX.utils.book_new()
    XLSX.utils.book_append_sheet(wb, ws, 'Sheet1')
    const buf = XLSX.write(wb, { bookType: 'xlsx', type: 'array' })
    const file = new File([buf], 'employee_import_template.xlsx')
    const { headers, rows } = await parseTableFile(file)
    expect(headers).toEqual(['department_ids', 'primary_dept_id', 'name'])
    expect(rows).toEqual([['1|2', '1', '张三']])
  })

  it.each(['xlsx', 'xls'] as const)('preserves identifiers, blank cells and formatted dates in %s imports', async (bookType) => {
    const ws = XLSX.utils.aoa_to_sheet([
      ['employee_no/工号', 'name/姓名', 'phone/电话', 'hire_date/入职日期'],
      ['000123', '张三', '', 45292],
    ])
    ws.D2.z = 'yyyy-mm-dd'
    const wb = XLSX.utils.book_new()
    XLSX.utils.book_append_sheet(wb, ws, '员工')
    const file = new File([XLSX.write(wb, { bookType, type: 'array' })], `employees.${bookType}`)
    expect(await parseTableFile(file)).toEqual({
      headers: ['employee_no', 'name', 'phone', 'hire_date'],
      rows: [['000123', '张三', '', '2024-01-01']],
    })
  })

  // The hints tell users which headers to write; every column the import accepts must be listed.
  it('import hints list every column of the matching template', () => {
    const employee = [
      'name', 'english_name', 'employee_no', 'wecom_userid', 'gender', 'email', 'phone', 'telephone', 'alias',
      'position', 'base_level', 'tech_stack', 'hire_date', 'department_ids', 'primary_dept_id', 'base_city', 'workplace',
    ]
    const project = [
      'client_name', 'name', 'code', 'bu_name', 'description', 'phase', 'owner_employee_no', 'project_manager_employee_no',
      'client_owner_name', 'client_owner_phone', 'start_date', 'end_date', 'estimated_end_date', 'contract_amount',
      'billing_type', 'billing_frequency', 'notes',
    ]
    const hint = (path: string) => {
      let node: unknown = zh
      for (const k of path.split('.')) node = (node as Record<string, unknown>)[k]
      return node as string
    }
    for (const key of employee) expect(hint('employee.import.csvHint')).toContain(key)
    for (const key of project) expect(hint('project.import.hint')).toContain(key)
  })
})
