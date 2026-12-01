import { describe, expect, it } from 'vitest'
import { techDirection } from './techDirection'

describe('techDirection', () => {
  it('reads a single side from the stacks', () => {
    expect(techDirection(['React'])).toBe('frontend')
    expect(techDirection(['Java', 'Docker'])).toBe('backend')
    expect(techDirection(['iOS'])).toBe('mobile')
    expect(techDirection(['大数据'])).toBe('data')
    expect(techDirection(['Kubernetes'])).toBe('ops')
  })

  it('reads frontend and backend together as 全栈', () => {
    expect(techDirection(['Java', 'React'])).toBe('fullstack')
    expect(techDirection(['Go', 'TypeScript'])).toBe('fullstack')
  })

  it('lets a database alone say nothing, and does not make a frontend developer 全栈', () => {
    expect(techDirection(['MySQL'])).toBeNull()
    expect(techDirection(['React', 'MySQL', 'Redis'])).toBe('frontend')
  })

  it('has no direction for an empty or unknown stack list', () => {
    expect(techDirection([])).toBeNull()
    expect(techDirection(null)).toBeNull()
    expect(techDirection(['某种新语言'])).toBeNull()
  })

  it('ignores case and spaces in the stored name', () => {
    expect(techDirection([' react '])).toBe('frontend')
    expect(techDirection(['NODE.JS'])).toBe('backend')
  })
})
