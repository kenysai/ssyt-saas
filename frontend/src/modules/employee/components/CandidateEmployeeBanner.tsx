import { Alert, Button, Checkbox } from 'antd'
import { useTranslation } from 'react-i18next'
import { Box, Text } from '@/ui'
import type { DuplicateMatch } from '@/modules/recruit/api'
import { listJoin } from '@/utils/list'

// The field names the draft can name as "could not be taken from the offer", and the employee form label of each.
const DROPPED_FIELD_KEYS: Record<string, string> = {
  company_id: 'employee.field.company',
  workplace_id: 'employee.field.workplace',
  base_city: 'employee.field.baseCity',
  project_id: 'employee.field.project',
}

interface CandidateEmployeeBannerProps {
  candidateName: string
  dropped: { field: string; reason: string }[]
  matches: DuplicateMatch[]
  confirmDuplicates: boolean
  onConfirmDuplicatesChange: (v: boolean) => void
  canMarkOnboarded: boolean // the candidate is 待入职 now: the switch only means something then
  markOnboarded: boolean
  onMarkOnboardedChange: (v: boolean) => void
  salary: number | null // the offer's monthly pay; null when the user may not write HR profiles (or there is none)
  writeSalary: boolean
  onWriteSalaryChange: (v: boolean) => void
  salaryElsewhere: boolean // the user may not write HR profiles: say who can
  onLink: (employeeId: number) => void
  linking: boolean
}

// Above the employee form when it is opened for a candidate: where the values come from, what could not be
// taken, the employees that may be the same person (with the way out of each), and the three switches.
export function CandidateEmployeeBanner(props: CandidateEmployeeBannerProps) {
  const { t } = useTranslation()
  const { matches } = props
  const blocked = matches.some((m) => m.block)
  const needsConfirm = matches.some((m) => !m.block)
  const droppedFields = listJoin(props.dropped.map((d) => t(DROPPED_FIELD_KEYS[d.field] ?? d.field)))

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1, mb: 2 }}>
      <Alert type="info" showIcon title={t('employee.label.fromCandidateBanner', { name: props.candidateName })} />
      {props.dropped.length > 0 && (
        <Alert type="warning" showIcon title={t('employee.label.fromCandidateDropped', { fields: droppedFields })} />
      )}
      {matches.length > 0 && (
        <Alert
          type={blocked ? 'error' : 'warning'}
          showIcon
          title={<Text variant="body2">{t(blocked ? 'employee.warning.duplicateBlock' : 'employee.warning.duplicateConfirm')}</Text>}
          description={
            <>
              {matches.map((m, i) => (
                <Box key={m.employee_id ?? `hidden-${i}`} sx={{ display: 'flex', alignItems: 'center', gap: 1, mt: 0.5 }}>
                  {m.visible && m.employee_id != null ? (
                    <>
                      <Text variant="body2" sx={{ flex: 1 }}>
                        {[
                          `${m.name} (${m.employee_no})`,
                          m.status && t(`employee.status.${m.status}`, { defaultValue: m.status }),
                          listJoin(m.reasons.map((r) => t(`employee.label.duplicateReason.${r}`))),
                        ].filter(Boolean).join(' · ')}
                      </Text>
                      <Button size="small" disabled={props.linking} onClick={() => props.onLink(m.employee_id!)}>
                        {t('employee.action.linkToEmployee')}
                      </Button>
                    </>
                  ) : (
                    <Text variant="body2">{t('employee.warning.duplicateHidden')}</Text>
                  )}
                </Box>
              ))}
              {needsConfirm && !blocked && (
                <Checkbox
                  checked={props.confirmDuplicates}
                  onChange={(e) => props.onConfirmDuplicatesChange(e.target.checked)}
                >
                  {t('employee.field.confirmNotSame')}
                </Checkbox>
              )}
            </>
          }
        />
      )}
      <Box sx={{ display: 'flex', flexDirection: 'column' }}>
        {props.canMarkOnboarded && (
          <Checkbox checked={props.markOnboarded} onChange={(e) => props.onMarkOnboardedChange(e.target.checked)}>
            {t('employee.field.markOnboarded')}
          </Checkbox>
        )}
        {props.salary != null && (
          <Checkbox checked={props.writeSalary} onChange={(e) => props.onWriteSalaryChange(e.target.checked)}>
            {t('employee.field.writeSalary', { salary: props.salary.toLocaleString() })}
          </Checkbox>
        )}
        {props.salary == null && props.salaryElsewhere && (
          <Text variant="caption" color="text.secondary">{t('employee.label.salaryElsewhere')}</Text>
        )}
      </Box>
    </Box>
  )
}
