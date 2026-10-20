import i18n from 'i18next'

// The error part of the backend's envelope: { success: false, error: { code, message, details } }.
export interface ApiErrorBody {
  code?: string
  message?: string
  details?: unknown
}

// The error body of a failed apiClient call (an axios error carrying the envelope), if there is one.
export function apiErrorBody(err: unknown): ApiErrorBody | undefined {
  return (err as { response?: { data?: { error?: ApiErrorBody } } })?.response?.data?.error
}

// What to tell the user about an error body: the wording of its code (errors.<CODE>) in the user's language, filled in
// from its details (a field name is shown by its label errors.field.<name>, a path or query parameter by
// errors.param.<name>, else by the field label of the same name); else the server's own message; else the caller's
// fallback. A JavaScript Error's own text (axios' "Request failed with status code 400") is never shown.
export function errorBodyMessage(body: ApiErrorBody | null | undefined, fallback: string): string {
  if (body?.code && i18n.exists(`errors.${body.code}`)) {
    const details = body.details && typeof body.details === 'object' ? (body.details as Record<string, unknown>) : {}
    const values: Record<string, unknown> = { ...details }
    if (typeof details.field === 'string') {
      values.field = i18n.t(`errors.field.${details.field}`, { defaultValue: details.field })
    }
    if (typeof details.param === 'string') {
      values.param = i18n.t([`errors.param.${details.param}`, `errors.field.${details.param}`], { defaultValue: details.param })
    }
    return i18n.t(`errors.${body.code}`, values)
  }
  return body?.message || fallback
}

// The message for a failed apiClient call (thrown axios error).
export function apiErrorMessage(err: unknown, fallback: string): string {
  return errorBodyMessage(apiErrorBody(err), fallback)
}

// The message for an envelope that came back with success: false instead of being thrown.
export function envelopeErrorMessage(envelope: { error?: ApiErrorBody | null } | null | undefined, fallback: string): string {
  return errorBodyMessage(envelope?.error, fallback)
}

// The message for a failed row of an import result: its error_code and error_details, else its error text.
export function importRowErrorMessage(
  row: { error?: string; error_code?: string; error_details?: Record<string, unknown> | null },
  fallback: string,
): string {
  return errorBodyMessage({ code: row.error_code, message: row.error, details: row.error_details }, fallback)
}
