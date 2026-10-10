import { describe, expect, it } from 'vitest'
import type { MenuDef } from './api'
import { missingNeeds } from './menuNeeds'

const menus: MenuDef[] = [
  { code: 'menu:projects', name: '项目管理', needs: [['project:view']] },
  { code: 'menu:dashboard', name: '仪表盘', needs: [['dashboard:view', 'report:view']] },
  { code: 'menu:departments', name: '部门管理', needs: null },
]

describe('missingNeeds', () => {
  it('names a shown menu whose page the role cannot read', () => {
    const out = missingNeeds(menus, ['menu:projects'], [])
    expect(out).toHaveLength(1)
    expect(out[0].menu.code).toBe('menu:projects')
    expect(out[0].anyOf).toEqual(['project:view'])
  })
  it('is satisfied by any one permission of the list', () => {
    expect(missingNeeds(menus, ['menu:dashboard'], ['report:view'])).toEqual([])
    expect(missingNeeds(menus, ['menu:dashboard'], ['dashboard:view'])).toEqual([])
    expect(missingNeeds(menus, ['menu:dashboard'], ['project:view'])).toHaveLength(1)
  })
  it('ignores menus the role does not show and menus that need nothing', () => {
    expect(missingNeeds(menus, [], [])).toEqual([])
    expect(missingNeeds(menus, ['menu:departments'], [])).toEqual([])
  })
})
