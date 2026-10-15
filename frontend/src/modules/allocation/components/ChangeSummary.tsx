import { useTranslation } from 'react-i18next'
import type { AssignmentChangeLog } from '../api'
import { changeSentence } from './changeSentence'

// The "what changed" cell of the change history: one readable sentence per row.
export function ChangeSummary({ row }: { row: AssignmentChangeLog }) {
  const { t } = useTranslation()
  return <span>{changeSentence(t, row)}</span>
}
