import type { QueryClient } from '@tanstack/react-query'
import type { TFunction } from 'i18next'
import { apiErrorMessage } from '@/utils/apiError'
import { formatDate } from '@/utils/date'

// An assignment is read by the allocation, employee and project screens, so a change to one
// refreshes all three, wherever the change was made.
export function invalidateAssignmentQueries(queryClient: QueryClient) {
  queryClient.invalidateQueries({ queryKey: ['allocations'] })
  queryClient.invalidateQueries({ queryKey: ['employees'] })
  queryClient.invalidateQueries({ queryKey: ['projects'] })
}

// Why putting a person on a project failed, in the user's language. The server names the earlier, ended
// assignment the new period clashes with.
export function joinErrorMessage(e: unknown, t: TFunction): string {
  const details = (e as { response?: { data?: { error?: { details?: Record<string, string> } } } })?.response?.data?.error?.details
  if (details?.reason === 'overlaps_ended_assignment') {
    return t('allocation.remove.overlapsEnded', { project: details.project, from: formatDate(details.join_date), to: formatDate(details.end_date) })
  }
  return apiErrorMessage(e, t('allocation.toast.joinFailed'))
}
