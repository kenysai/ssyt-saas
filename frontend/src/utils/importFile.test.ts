import { describe, expect, it } from 'vitest'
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
})
