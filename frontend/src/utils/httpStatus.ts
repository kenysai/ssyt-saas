// The HTTP status of a failed apiClient call, or undefined when there was no response.
export function httpStatus(e: unknown): number | undefined {
  return (e as { response?: { status?: number } })?.response?.status
}
