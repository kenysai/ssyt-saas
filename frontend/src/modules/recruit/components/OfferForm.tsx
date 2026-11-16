import { useEffect, useState } from 'react'
import { Button, Form, Input, Select } from 'antd'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog } from '@/components'
import { Box, Text, type Sx } from '@/ui'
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

// The form's two columns: one field on a narrow screen, two from `sm` up, and a `wide` field across both. The rows are
// spaced by the form's own item margin, so the grid only needs the column gap.
const FORM: Sx = { display: 'grid', gridTemplateColumns: { xs: 'minmax(0, 1fr)', sm: 'repeat(2, minmax(0, 1fr))' }, columnGap: 2 }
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
export function OfferForm({ form: offer, onChange, companies, workplaces, isNew, busy, onSubmit, onCancel }: OfferFormProps) {
  const { t } = useTranslation()
  // The fields live in the form: it holds the values, marks what a new offer must have (a company, a salary, a start
  // date) and hands over only a form that has them. The parent keeps its own copy of the values, because the preview
  // and the save are outside this form.
  const [form] = Form.useForm<OfferFormState>()
  const [oddSalary, setOddSalary] = useState<'low' | 'high' | null>(null)

  useEffect(() => {
    form.setFieldsValue(offer)
  }, [offer, form])

  const filled = () => form.getFieldsValue(true) as OfferFormState

  // A new company no longer drops the workplace: a workplace belongs to a company or a client, not to the company
  // issuing the offer, so it stays valid.
  const pickWorkplace = (id: string) => {
    const w = workplaces.find((x) => String(x.id) === id)
    if (w) {
      const next = applyWorkplace(filled(), w)
      form.setFieldsValue(next)
      onChange(next)
    } else {
      form.setFieldValue('workplaceId', '')
      onChange({ ...filled(), workplaceId: '' })
    }
  }

  // An existing draft is saved as it is; a new offer is previewed first, which asks twice about a salary outside the
  // usual range.
  const submit = (values: OfferFormState) => {
    if (!isNew) return onSubmit()
    const salary = salaryCheck(values.salaryValue)
    if (salary === 'low' || salary === 'high') return setOddSalary(salary)
    onSubmit()
  }

  const amount = Number(offer.salaryValue).toLocaleString('zh-CN')
  const text = (name: keyof OfferFormState, label: string, extra: TextOptions = {}) => {
    const item = (
      <Form.Item name={name} label={label}>
        {extra.multiline ? (
          <Input.TextArea
            autoSize={{ minRows: extra.minRows }}
            maxLength={extra.maxLength}
            placeholder={extra.placeholder}
          />
        ) : (
          <Input
            type={extra.type}
            min={extra.min}
            max={extra.max}
            maxLength={extra.maxLength}
            placeholder={extra.placeholder}
          />
        )}
      </Form.Item>
    )
    // A field that takes the whole row is put in a box of its own, so the grid can place it across both columns.
    return extra.wide ? <Box sx={WIDE}>{item}</Box> : item
  }

  return (
    <Form form={form} layout="vertical" initialValues={offer} onValuesChange={() => onChange(filled())} onFinish={submit}>
      <Box sx={FORM}>
        <Form.Item
          name="companyId"
          label={t('recruit.field.offer.company_id')}
          rules={[{ required: isNew, message: t('recruit.message.offerCompanyRequired') }]}
          extra={companies.length === 0 ? t('recruit.label.offer.noCompany') : t('recruit.label.offer.companyHint')}
        >
          <Select
            disabled={companies.length === 0}
            options={companiesDefaultFirst(companies).map((c) => ({
              value: String(c.id),
              label: c.display_name === c.name ? c.name : `${c.display_name} · ${c.name}`,
            }))}
          />
        </Form.Item>
        {workplaces.length > 0 && (
          <Form.Item name="workplaceId" label={t('recruit.field.offer.workplace_id')} extra={t('recruit.label.offer.workplaceHint')}>
            <Select
              onChange={pickWorkplace}
              options={[
                { value: '', label: t('recruit.label.offer.noWorkplace') },
                ...workplaces.map((w) => ({ value: String(w.id), label: w.name })),
              ]}
            />
          </Form.Item>
        )}
        {text('position', t('recruit.field.offer.position'), { maxLength: 128 })}
        {/* A salary is a positive number, not merely something filled in: the emptier keys are refused here. */}
        <Form.Item
          name="salaryValue"
          label={t('recruit.field.offer.salary_value')}
          required={isNew}
          rules={isNew ? [{
            validator: (_, value: string) =>
              (salaryCheck(String(value ?? '')) === 'missing' ? Promise.reject(new Error(t('recruit.label.offer.salaryRequired'))) : Promise.resolve()),
          }] : []}
        >
          <Input type="number" min={0} />
        </Form.Item>
        {text('salaryStructure', t('recruit.field.offer.salary_structure'), { wide: true, maxLength: 500 })}
        {text('contractYears', t('recruit.field.offer.contract_years'), { type: 'number', min: 1, max: 10 })}
        {text('probationMonths', t('recruit.field.offer.probation_months'), { type: 'number', min: 0, max: 12 })}
        {text('probationSalaryRate', t('recruit.field.offer.probation_salary_rate'), { type: 'number', min: 1, max: 100 })}
        {text('onboardTime', t('recruit.field.offer.onboard_time'), { placeholder: t('recruit.placeholder.offerOnboardTime'), maxLength: 64 })}
        {text('workHours', t('recruit.field.offer.work_hours'), { maxLength: 256 })}
        <Form.Item
          name="onboardDate"
          label={t('recruit.field.offer.onboard_date')}
          rules={[{ required: isNew, message: t('recruit.label.offer.dateRequired') }]}
        >
          <Input type="date" />
        </Form.Item>
        {text('workLocation', t('recruit.field.offer.work_location'), { wide: true, placeholder: t('recruit.placeholder.offerWorkLocation'), maxLength: 512 })}
        {text('socialInsuranceNote', t('recruit.field.offer.social_insurance_note'), { wide: true, multiline: true, minRows: 3, maxLength: 1000 })}
        {text('benefits', t('recruit.field.offer.benefits'), { wide: true, maxLength: 1000 })}
        {text('notes', t('recruit.field.offer.notes'), { wide: true, multiline: true, minRows: 2, placeholder: t('recruit.placeholder.offerNotes'), maxLength: 4000 })}
        {isNew && <Text sx={WIDE} variant="caption" color="text.secondary">{t('recruit.label.offer.requiredHint')}</Text>}
        <Box sx={{ ...WIDE, display: 'flex', justifyContent: 'flex-end', gap: 1 }}>
          <Button onClick={onCancel} disabled={busy}>{t('common.action.cancel')}</Button>
          <Button type="primary" onClick={() => form.submit()} disabled={busy}>{isNew ? t('recruit.action.offerPreview') : t('common.action.save')}</Button>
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
    </Form>
  )
}
