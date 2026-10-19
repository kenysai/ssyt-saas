import { describe, expect, it } from 'vitest'
import i18n from 'i18next'
import { validatePassword } from './password'

const t = i18n.t.bind(i18n)

describe('validatePassword', () => {
  it('rejects short passwords', () => {
    expect(validatePassword(t, 'Ab1')).toBe(t('user.toast.passwordTooShort'))
  })
  it('requires upper, lower and digit', () => {
    const msg = t('user.toast.passwordComplexity')
    expect(validatePassword(t, 'abcdefgh1')).toBe(msg)
    expect(validatePassword(t, 'ABCDEFGH1')).toBe(msg)
    expect(validatePassword(t, 'Abcdefgh')).toBe(msg)
  })
  it('accepts a strong password', () => {
    expect(validatePassword(t, 'Abcdefg1')).toBeNull()
  })
})
