import { describe, expect, it } from 'vitest'
import { resolveNav } from './nav'

// The labels the app ships with, read from the translation files the way i18next does at runtime.
import zh from '@/locales/zh.json'

const t = (key: string) => {
  const value = key.split('.').reduce<unknown>((node, part) => (node as Record<string, unknown> | undefined)?.[part], zh)
  return typeof value === 'string' ? value : key
}

describe('resolveNav', () => {
  it('names a child page after the child and keeps the module as the parent link', () => {
    const { crumbs, title } = resolveNav('/hr/candidates', t)
    expect(title).toBe('候选人管理')
    expect(crumbs.map((c) => c.label)).toEqual(['首页', '招聘管理', '候选人管理'])
    expect(crumbs[1].href).toBe('/hr/candidates')
  })

  // An overview child sits on its parent's own path: "概览" alone would not say which module.
  it('names an overview page after its module', () => {
    expect(resolveNav('/allocation', t).title).toBe('资源调度')
    expect(resolveNav('/projects', t).title).toBe('项目管理')
  })

  it('names a report page after the report', () => {
    expect(resolveNav('/reports/bench-overload', t).title).toBe('闲置与负荷预警')
  })

  it('names a toolbox page after the tool', () => {
    const { crumbs, title } = resolveNav('/tools/invoice', t)
    expect(title).toBe(crumbs[crumbs.length - 1].label)
    expect(crumbs.map((c) => c.label).slice(0, 2)).toEqual(['首页', '工具箱'])
  })

  it('names a page that is not on the rail', () => {
    expect(resolveNav('/users', t).title).toBe('用户管理')
    expect(resolveNav('/settings', t).title).toBe('个人设置')
  })

  it('says nothing rather than guessing about a path the navigation does not know', () => {
    const { crumbs, title } = resolveNav('/no-such-page', t)
    expect(title).toBe('')
    expect(crumbs).toHaveLength(1)
  })
})
