import { useState } from 'react'
import { Button, Input, Select } from 'antd'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog } from '@/components'
import { Box, Field, Text, type Sx } from '@/ui'
import type { Company } from '@/modules/company/api'
import type { Workplace } from '@/modules/workplace/api'
import { applyWorkplace, companiesDefaultFirst, salaryCheck, type OfferFormState } from '../offerUtils'

interface OfferFormProps {
  form: OfferFormState
  onChange: (form: OfferFormState) => void
  companies: Company[] // the companies that may issue offers
  workplaces: Workplace[] // the active workplaces; any of them may be the offer's base
  isNew: boolean // a new offer is checked and previewed first; an existing draft is saved as it is
  busy?: boolean
  onSubmit: () => void
  onCancel: () => void
}

// The form's two columns: one field on a narrow screen, two from `sm` up, and a `wide` field across both.
const FORM: Sx = { display: 'grid', gridTemplateColumns: { xs: 'minmax(0, 1fr)', sm: 'repeat(2, minmax(0, 1fr))' }, gap: 2 }
const WIDE: Sx = { gridColumn: { sm: '1 / -1' } }

interface TextOptions {
  wide?: boolean
  multiline?: boolean
  minRows?: number
  type?: 'text' | 'number'
  placeholder?: string
  min?: number
  max?: number
  maxLength?: number
}

// The offer form. Nothing a company would own is filled in for HR: the texts start empty, and a workplace, when HR
// picks one, brings its address and offer defaults.
export function OfferForm({ form, onChange, companies, workplaces, isNew, busy, onSubmit, onCancel }: OfferFormProps) {
  const { t } = useTranslation()
  const [errors, setErrors] = useState<{ company?: string; salary?: string; date?: string }>({})
  const [oddSalary, setOddSalary] = useState<'low' | 'high' | null>(null)

  const set = (patch: Partial<OfferFormState>) => onChange({ ...form, ...patch })

  // A new company no longer drops the workplace: a workplace belongs to a company or a client, not to the company
  // issuing the offer, so it stays valid.
  const pickCompany = (companyId: string) => set({ companyId })

  const pickWorkplace = (id: string) => {
    const w = workplaces.find((x) => String(x.id) === id)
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
  const text = (name: keyof OfferFormState, label: string, extra: TextOptions = {}) => (
    <Field label={label} sx={extra.wide ? WIDE : undefined}>
      {extra.multiline ? (
        <Input.TextArea
          autoSize={{ minRows: extra.minRows }}
          maxLength={extra.maxLength}
          placeholder={extra.placeholder}
          value={form[name]}
          onChange={(e) => set({ [name]: e.target.value })}
        />
      ) : (
        <Input
          type={extra.type}
          min={extra.min}
          max={extra.max}
          maxLength={extra.maxLength}
          placeholder={extra.placeholder}
          value={form[name]}
          onChange={(e) => set({ [name]: e.target.value })}
        />
      )}
    </Field>
  )

  return (
    <Box sx={FORM}>
      <Field
        label={t('recruit.field.offer.company_id')}
        required
        error={!!errors.company}
        helperText={errors.company ?? (companies.length === 0 ? t('recruit.label.offer.noCompany') : t('recruit.label.offer.companyHint'))}
      >
        <Select
          value={form.companyId}
          disabled={companies.length === 0}
          onChange={pickCompany}
          options={companiesDefaultFirst(companies).map((c) => ({
            value: String(c.id),
            label: c.display_name === c.name ? c.name : `${c.display_name} · ${c.name}`,
          }))}
        />
      </Field>
      {workplaces.length > 0 && (
        <Field label={t('recruit.field.offer.workplace_id')} helperText={t('recruit.label.offer.workplaceHint')}>
          <Select
            value={form.workplaceId}
            onChange={pickWorkplace}
            options={[
              { value: '', label: t('recruit.label.offer.noWorkplace') },
              ...workplaces.map((w) => ({ value: String(w.id), label: w.name })),
            ]}
          />
        </Field>
      )}
      {text('position', t('recruit.field.offer.position'), { maxLength: 128 })}
      <Field
        label={t('recruit.field.offer.salary_value')}
        required={isNew}
        error={!!errors.salary}
        helperText={errors.salary}
      >
        <Input
          type="number"
          min={0}
          value={form.salaryValue}
          onChange={(e) => { set({ salaryValue: e.target.value }); setErrors((x) => ({ ...x, salary: undefined })) }}
        />
      </Field>
      {text('salaryStructure', t('recruit.field.offer.salary_structure'), { wide: true, maxLength: 500 })}
      {text('contractYears', t('recruit.field.offer.contract_years'), { type: 'number', min: 1, max: 10 })}
      {text('probationMonths', t('recruit.field.offer.probation_months'), { type: 'number', min: 0, max: 12 })}
      {text('probationSalaryRate', t('recruit.field.offer.probation_salary_rate'), { type: 'number', min: 1, max: 100 })}
      {text('onboardTime', t('recruit.field.offer.onboard_time'), { placeholder: t('recruit.placeholder.offerOnboardTime'), maxLength: 64 })}
      {text('workHours', t('recruit.field.offer.work_hours'), { maxLength: 256 })}
      <Field
        label={t('recruit.field.offer.onboard_date')}
        required={isNew}
        error={!!errors.date}
        helperText={errors.date}
      >
        <Input
          type="date"
          value={form.onboardDate}
          onChange={(e) => { set({ onboardDate: e.target.value }); setErrors((x) => ({ ...x, date: undefined })) }}
        />
      </Field>
      {text('workLocation', t('recruit.field.offer.work_location'), { wide: true, placeholder: t('recruit.placeholder.offerWorkLocation'), maxLength: 512 })}
      {text('socialInsuranceNote', t('recruit.field.offer.social_insurance_note'), { wide: true, multiline: true, minRows: 3, maxLength: 1000 })}
      {text('benefits', t('recruit.field.offer.benefits'), { wide: true, maxLength: 1000 })}
      {text('notes', t('recruit.field.offer.notes'), { wide: true, multiline: true, minRows: 2, placeholder: t('recruit.placeholder.offerNotes'), maxLength: 4000 })}
      {isNew && <Text sx={WIDE} variant="caption" color="text.secondary">{t('recruit.label.offer.requiredHint')}</Text>}
      <Box sx={{ ...WIDE, display: 'flex', justifyContent: 'flex-end', gap: 1 }}>
        <Button onClick={onCancel} disabled={busy}>{t('common.action.cancel')}</Button>
        <Button type="primary" onClick={submit} disabled={busy}>{isNew ? t('recruit.action.offerPreview') : t('common.action.save')}</Button>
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
