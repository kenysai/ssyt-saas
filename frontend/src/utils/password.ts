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

// Extracts the backend error message from an axios error for toast display.
export function apiErrorMessage(e: unknown, fallback: string): string {
  const data = (e as { response?: { data?: { error?: { message?: string } } } })?.response?.data
  if (data?.error?.message) return data.error.message
  return fallback
}
