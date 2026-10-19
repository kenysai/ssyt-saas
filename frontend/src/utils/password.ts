import type { TFunction } from 'i18next'

// Mirrors backend ValidatePasswordStrength: 8+ chars, upper, lower, digit.
// Returns an i18n error message, or null when the password is acceptable.
export function validatePassword(t: TFunction, password: string): string | null {
  if (password.length < 8) return t('user.toast.passwordTooShort')
  if (!/[a-z]/.test(password) || !/[A-Z]/.test(password) || !/[0-9]/.test(password)) {
    return t('user.toast.passwordComplexity')
  }
  return null
}
