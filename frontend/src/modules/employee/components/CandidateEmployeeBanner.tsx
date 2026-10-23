import { Alert, Box, Button, Checkbox, FormControlLabel, Typography } from '@mui/material'
import { useTranslation } from 'react-i18next'
import type { DuplicateMatch } from '@/modules/recruit/api'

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
  const droppedFields = props.dropped.map((d) => t(DROPPED_FIELD_KEYS[d.field] ?? d.field)).join('、')

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1, mb: 2 }}>
      <Alert severity="info">{t('employee.label.fromCandidateBanner', { name: props.candidateName })}</Alert>
      {props.dropped.length > 0 && <Alert severity="warning">{t('employee.label.fromCandidateDropped', { fields: droppedFields })}</Alert>}
      {matches.length > 0 && (
        <Alert severity={blocked ? 'error' : 'warning'}>
          <Typography variant="body2">{t(blocked ? 'employee.warning.duplicateBlock' : 'employee.warning.duplicateConfirm')}</Typography>
          {matches.map((m, i) => (
            <Box key={m.employee_id ?? `hidden-${i}`} sx={{ display: 'flex', alignItems: 'center', gap: 1, mt: 0.5 }}>
              {m.visible && m.employee_id != null ? (
                <>
                  <Typography variant="body2" sx={{ flex: 1 }}>
                    {[
                      `${m.name} (${m.employee_no})`,
                      m.status && t(`employee.status.${m.status}`, { defaultValue: m.status }),
                      m.reasons.map((r) => t(`employee.label.duplicateReason.${r}`)).join('、'),
                    ].filter(Boolean).join(' · ')}
                  </Typography>
                  <Button size="small" variant="outlined" disabled={props.linking} onClick={() => props.onLink(m.employee_id!)}>
                    {t('employee.action.linkToEmployee')}
                  </Button>
                </>
              ) : (
                <Typography variant="body2">{t('employee.warning.duplicateHidden')}</Typography>
              )}
            </Box>
          ))}
          {needsConfirm && !blocked && (
            <FormControlLabel
              control={<Checkbox size="small" checked={props.confirmDuplicates} onChange={(e) => props.onConfirmDuplicatesChange(e.target.checked)} />}
              label={t('employee.field.confirmNotSame')}
            />
          )}
        </Alert>
      )}
      <Box sx={{ display: 'flex', flexDirection: 'column' }}>
        {props.canMarkOnboarded && (
          <FormControlLabel
            control={<Checkbox size="small" checked={props.markOnboarded} onChange={(e) => props.onMarkOnboardedChange(e.target.checked)} />}
            label={t('employee.field.markOnboarded')}
          />
        )}
        {props.salary != null && (
          <FormControlLabel
            control={<Checkbox size="small" checked={props.writeSalary} onChange={(e) => props.onWriteSalaryChange(e.target.checked)} />}
            label={t('employee.field.writeSalary', { salary: props.salary.toLocaleString() })}
          />
        )}
        {props.salary == null && props.salaryElsewhere && (
          <Typography variant="caption" color="text.secondary">{t('employee.label.salaryElsewhere')}</Typography>
        )}
      </Box>
    </Box>
  )
}
