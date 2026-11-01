import { describe, expect, it } from 'vitest'
import { resolveDepartmentCell } from './importDepartments'

// 1 = 数字盛世, 2 = 数字盛世/BU5, 3 = 子公司, 4 = 子公司/BU5
const paths = { 1: '数字盛世', 2: '数字盛世/BU5', 3: '子公司', 4: '子公司/BU5' }

describe('resolveDepartmentCell', () => {
  it('keeps numeric IDs as they are', () => {
    expect(resolveDepartmentCell('2|4', paths)).toEqual({ ids: [2, 4], unmatched: [] })
  })

  it('matches a department name at any depth, and a whole path', () => {
    expect(resolveDepartmentCell('数字盛世/BU5', paths)).toEqual({ ids: [2], unmatched: [] })
    expect(resolveDepartmentCell('子公司|数字盛世', paths)).toEqual({ ids: [3, 1], unmatched: [] })
    expect(resolveDepartmentCell('子公司/BU5', paths).ids).toEqual([4])
  })

  it('reports a name that is ambiguous (BU5 exists under two parents), unknown, or has no leading part (the WeCom path)', () => {
    expect(resolveDepartmentCell('BU5', paths).unmatched).toEqual(['BU5'])
    expect(resolveDepartmentCell('数字盛世/不存在', paths).unmatched).toEqual(['数字盛世/不存在'])
    expect(resolveDepartmentCell('江苏盛世云图数字科技有限公司/BU5', paths).unmatched).toEqual(['江苏盛世云图数字科技有限公司/BU5'])
  })

  it('drops duplicates, and treats a deployment with no departments as nothing to match', () => {
    expect(resolveDepartmentCell('2,2,数字盛世/BU5', paths).ids).toEqual([2])
    expect(resolveDepartmentCell('BU5', {})).toEqual({ ids: [], unmatched: ['BU5'] })
    expect(resolveDepartmentCell('', paths)).toEqual({ ids: [], unmatched: [] })
  })
})
