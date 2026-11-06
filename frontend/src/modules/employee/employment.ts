import type { Employee } from './api'
import { businessToday, dateOnly } from '@/utils/date'

// The employment views of the employee list, as the server names them.
export type EmploymentView = 'current' | 'left' | 'all'

// What a row is, in words: the stored status is not enough, because a resignation dated in the future is already
// status='resigned' while the person is still on the payroll. Mirrors employment.Condition on the server.
export type EmploymentState = 'current' | 'upcoming' | 'left' | 'pending' | 'inactive'

export function employmentState(
  e: Pick<Employee, 'status' | 'hire_date' | 'resign_date'>,
  today = businessToday(),
): EmploymentState {
  if (e.status === 'resigned') {
    const resignDate = dateOnly(e.resign_date)
    return resignDate && resignDate > today ? 'upcoming' : 'left'
  }
  const hireDate = dateOnly(e.hire_date)
  if (hireDate && hireDate > today) return 'pending'
  if (e.status === 'active') return 'current'
  return 'inactive'
}
