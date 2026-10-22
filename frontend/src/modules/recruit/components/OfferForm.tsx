import { useState } from 'react'
import { Box, Button, MenuItem, TextField, Typography } from '@mui/material'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog } from '@/components'
import type { Company } from '@/modules/company/api'
import type { Workplace } from '@/modules/workplace/api'
import { applyWorkplace, companiesDefaultFirst, salaryCheck, type OfferFormState } from '../offerUtils'

interface OfferFormProps {
  form: OfferFormState
  onChange: (form: OfferFormState) => void
  companies: Company[] // the companies that may issue offers
  workplaces: Workplace[] // the active workplaces; the form offers those of the chosen company
  isNew: boolean // a new offer is checked and previewed first; an existing draft is saved as it is
  busy?: boolean
  onSubmit: () => void
  onCancel: () => void
}

// The offer form. Nothing a company would own is filled in for HR: the texts start empty, and a workplace, when HR
// picks one, brings its address and offer defaults.
export function OfferForm({ form, onChange, companies, workplaces, isNew, busy, onSubmit, onCancel }: OfferFormProps) {
  const { t } = useTranslation()
  const [errors, setErrors] = useState<{ company?: string; salary?: string; date?: string }>({})
  const [oddSalary, setOddSalary] = useState<'low' | 'high' | null>(null)

  const set = (patch: Partial<OfferFormState>) => onChange({ ...form, ...patch })
  const companyWorkplaces = workplaces.filter((w) => String(w.company_id) === form.companyId)

  // A new company: the workplace goes, and with it what the workplace brought (base, address, salary structure,
  // social insurance note), which describes another company's site. Nothing is cleared when no workplace was picked.
  const pickCompany = (companyId: string) => {
    const brought = form.workplaceId ? { base: '', workLocation: '', salaryStructure: '', socialInsuranceNote: '' } : {}
    onChange({ ...form, ...brought, companyId, workplaceId: '' })
  }

  const pickWorkplace = (id: string) => {
    const w = companyWorkplaces.find((x) => String(x.id) === id)
    if (w) onChange(applyWorkplace(form, w))
    else set({ workplaceId: '' })
  }

  const submit = () => {
    if (!isNew) return onSubmit()
    const next: typeof errors = {}
    if (!form.companyId) next.company = t('recruit.message.offerCompanyRequired')
    const salary = salaryCheck(form.salaryValue)
    if (salary === 'missing') next.salary = t('recruit.label.offer.salaryRequired')
    if (!form.onboardDate) next.date = t('recruit.label.offer.dateRequired')
    setErrors(next)
    if (Object.keys(next).length > 0) return
    if (salary === 'low' || salary === 'high') return setOddSalary(salary)
    onSubmit()
  }

  const amount = Number(form.salaryValue).toLocaleString('zh-CN')
  const text = (name: keyof OfferFormState, label: string, extra: object = {}) => (
    <TextField size="small" fullWidth label={label} value={form[name]} onChange={(e) => set({ [name]: e.target.value })} {...extra} />
  )

  return (
    <Box sx={{ display: 'grid', gridTemplateColumns: { xs: 'minmax(0, 1fr)', sm: 'repeat(2, minmax(0, 1fr))' }, gap: 2, '& > .wide': { gridColumn: { sm: '1 / -1' } } }}>
      <TextField
        select
        required
        size="small"
        fullWidth
        label={t('recruit.field.offer.company_id')}
        value={form.companyId}
        disabled={companies.length === 0}
        error={!!errors.company}
        helperText={errors.company ?? (companies.length === 0 ? t('recruit.label.offer.noCompany') : t('recruit.label.offer.companyHint'))}
        onChange={(e) => pickCompany(e.target.value)}
      >
        {companiesDefaultFirst(companies).map((c) => (
          <MenuItem key={c.id} value={String(c.id)}>{c.display_name === c.name ? c.name : `${c.display_name} · ${c.name}`}</MenuItem>
        ))}
      </TextField>
      {companyWorkplaces.length > 0 && (
        <TextField
          select
          size="small"
          fullWidth
          label={t('recruit.field.offer.workplace_id')}
          value={form.workplaceId}
          helperText={t('recruit.label.offer.workplaceHint')}
          onChange={(e) => pickWorkplace(e.target.value)}
        >
          <MenuItem value="">{t('recruit.label.offer.noWorkplace')}</MenuItem>
          {companyWorkplaces.map((w) => <MenuItem key={w.id} value={String(w.id)}>{w.name}</MenuItem>)}
        </TextField>
      )}
      {text('position', t('recruit.field.offer.position'), { slotProps: { htmlInput: { maxLength: 128 } } })}
      <TextField
        required={isNew}
        size="small"
        fullWidth
        type="number"
        label={t('recruit.field.offer.salary_value')}
        value={form.salaryValue}
        error={!!errors.salary}
        helperText={errors.salary}
        slotProps={{ htmlInput: { min: 0 } }}
        onChange={(e) => { set({ salaryValue: e.target.value }); setErrors((x) => ({ ...x, salary: undefined })) }}
      />
      {text('salaryStructure', t('recruit.field.offer.salary_structure'), { className: 'wide', slotProps: { htmlInput: { maxLength: 500 } } })}
      {text('contractYears', t('recruit.field.offer.contract_years'), { type: 'number', slotProps: { htmlInput: { min: 1, max: 10 } } })}
      {text('probationMonths', t('recruit.field.offer.probation_months'), { type: 'number', slotProps: { htmlInput: { min: 0, max: 12 } } })}
      {text('probationSalaryRate', t('recruit.field.offer.probation_salary_rate'), { type: 'number', slotProps: { htmlInput: { min: 1, max: 100 } } })}
      {text('onboardTime', t('recruit.field.offer.onboard_time'), { placeholder: t('recruit.placeholder.offerOnboardTime'), slotProps: { htmlInput: { maxLength: 64 } } })}
      {text('workHours', t('recruit.field.offer.work_hours'), { slotProps: { htmlInput: { maxLength: 256 } } })}
      <TextField
        required={isNew}
        size="small"
        fullWidth
        type="date"
        label={t('recruit.field.offer.onboard_date')}
        value={form.onboardDate}
        error={!!errors.date}
        helperText={errors.date}
        slotProps={{ inputLabel: { shrink: true } }}
        onChange={(e) => { set({ onboardDate: e.target.value }); setErrors((x) => ({ ...x, date: undefined })) }}
      />
      {text('workLocation', t('recruit.field.offer.work_location'), { className: 'wide', placeholder: t('recruit.placeholder.offerWorkLocation'), slotProps: { htmlInput: { maxLength: 512 } } })}
      {text('socialInsuranceNote', t('recruit.field.offer.social_insurance_note'), { className: 'wide', multiline: true, minRows: 3, slotProps: { htmlInput: { maxLength: 1000 } } })}
      {text('benefits', t('recruit.field.offer.benefits'), { className: 'wide', slotProps: { htmlInput: { maxLength: 1000 } } })}
      {text('notes', t('recruit.field.offer.notes'), { className: 'wide', multiline: true, minRows: 2, placeholder: t('recruit.placeholder.offerNotes'), slotProps: { htmlInput: { maxLength: 4000 } } })}
      {isNew && <Typography className="wide" variant="caption" color="text.secondary">{t('recruit.label.offer.requiredHint')}</Typography>}
      <Box className="wide" sx={{ display: 'flex', justifyContent: 'flex-end', gap: 1 }}>
        <Button onClick={onCancel} disabled={busy}>{t('common.action.cancel')}</Button>
        <Button variant="contained" onClick={submit} disabled={busy}>{isNew ? t('recruit.action.offerPreview') : t('common.action.save')}</Button>
      </Box>

      <ConfirmDialog
        open={oddSalary !== null}
        title={t('recruit.dialog.offer.oddSalaryTitle')}
        message={t(`recruit.dialog.offer.oddSalary_${oddSalary ?? 'low'}`, { amount })}
        confirmText={t('recruit.action.offerSalaryOk')}
        onConfirm={() => { setOddSalary(null); onSubmit() }}
        onCancel={() => setOddSalary(null)}
      />
    </Box>
  )
}
