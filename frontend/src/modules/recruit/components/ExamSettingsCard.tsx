import { useEffect, useState } from 'react'
import { Alert, Button, Input, Select, Tag } from 'antd'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, InfoHint, useToast } from '@/components'
import { Box, Field, Text } from '@/ui'
import { recruitSettingsApi } from '../api'
import { examSettingsApi, type ExamSettingKey, type ExamSettings } from '../examApi'
import { errorMessage } from '../utils'

interface NumberDef { key: ExamSettingKey; type: 'text' | 'number'; step?: number; min?: number; max?: number }

const PARAMS: NumberDef[] = [
  { key: 'ai_exam_model', type: 'text' },
  { key: 'exam_token_ttl_days', type: 'number', step: 1, min: 1, max: 30 },
  { key: 'ai_exam_generate_temperature', type: 'number', step: 0.05, min: 0, max: 1.5 },
  { key: 'ai_exam_generate_max_tokens', type: 'number', step: 500, min: 1000, max: 16000 },
  { key: 'ai_exam_grade_temperature', type: 'number', step: 0.05, min: 0, max: 1.5 },
  { key: 'ai_exam_grade_max_tokens', type: 'number', step: 500, min: 1000, max: 16000 },
  { key: 'exam_rec_hire_pct', type: 'number', step: 1, min: 1, max: 100 },
  { key: 'exam_rec_caution_pct', type: 'number', step: 1, min: 0, max: 99 },
]
const PROMPTS: ExamSettingKey[] = ['prompt_exam_generate', 'prompt_exam_grade']

// What the outlined card and its content were: a hairline panel with the content's 16px padding.
const CARD = { border: '1px solid', borderColor: 'divider', borderRadius: 2 } as const
const CARD_BODY = { p: 2, display: 'flex', flexDirection: 'column', gap: 2 } as const
const ROW = { display: 'flex', alignItems: 'center', gap: 1, mt: 0.5, minHeight: 24 } as const

interface SettingsApi {
  save: (key: ExamSettingKey, value: string, onRefused?: () => void) => void
  reset: (key: ExamSettingKey) => void
  busy: boolean
}

// One value that is saved when the field is left (and only when it changed), with a mark when an administrator has set it.
function ParamField({ def, data, api }: { def: NumberDef; data: ExamSettings; api: SettingsApi }) {
  const { t } = useTranslation()
  const stored = data.values[def.key] ?? ''
  const [value, setValue] = useState(stored)
  useEffect(() => setValue(stored), [stored])
  const overridden = data.overridden.includes(def.key)
  const label = t(`recruit.exam.settings.label.${def.key}`)
  const isModel = def.key === 'ai_exam_model'
  const fallback = isModel ? (data.env_model ? t('recruit.exam.settings.fallsBackTo', { model: data.env_model }) : t('recruit.exam.settings.fallsBackEnv')) : ''

  return (
    <Box data-testid={`exam-param-${def.key}`}>
      <Field
        label={label}
        helperText={isModel && !value ? fallback : t(`recruit.exam.settings.help.${def.key}`, { defaultValue: '' })}
      >
        <Input
          type={def.type}
          value={value}
          disabled={api.busy}
          onChange={(e) => setValue(e.target.value)}
          onBlur={() => value.trim() !== stored && api.save(def.key, value, () => setValue(stored))}
          onKeyDown={(e) => e.key === 'Enter' && (e.target as HTMLInputElement).blur()}
          step={def.step}
          min={def.min}
          max={def.max}
        />
      </Field>
      <Box sx={ROW}>
        {overridden && <Tag color="processing">{t('recruit.intake.settings.customized')}</Tag>}
        {overridden && <Button size="small" onClick={() => api.reset(def.key)} disabled={api.busy}>{t('recruit.intake.settings.resetDefault')}</Button>}
        {!overridden && data.defaults[def.key] !== '' && <Text variant="caption" color="text.secondary">{t('recruit.intake.settings.default', { value: data.defaults[def.key] })}</Text>}
      </Box>
    </Box>
  )
}

// A prompt: collapsed it shows the length; opened it is edited in a monospace box and saved, or put back to the default.
function PromptEditor({ settingKey, data, api }: { settingKey: ExamSettingKey; data: ExamSettings; api: SettingsApi }) {
  const { t } = useTranslation()
  const stored = data.values[settingKey] ?? ''
  const [open, setOpen] = useState(false)
  const [draft, setDraft] = useState(stored)
  const [asking, setAsking] = useState(false)
  useEffect(() => setDraft(stored), [stored])
  const overridden = data.overridden.includes(settingKey)
  const dirty = draft !== stored
  const label = t(`recruit.exam.settings.label.${settingKey}`)

  return (
    <Box sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1 }} data-testid={`exam-prompt-${settingKey}`}>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, p: 1.5 }}>
        <Text variant="subtitle2" sx={{ flex: 1 }}>{label}</Text>
        {overridden && <Tag color="processing">{t('recruit.intake.settings.customized')}</Tag>}
        <Text variant="caption" color="text.secondary">{t('recruit.intake.settings.chars', { count: stored.length })}</Text>
        <Button size="small" aria-expanded={open} onClick={() => setOpen((v) => !v)}>{t(open ? 'recruit.intake.settings.collapse' : 'recruit.intake.settings.edit')}</Button>
      </Box>
      {/* Collapsed until opened, and unmounted again when it is closed: the draft goes with it, as it did. */}
      {open && (
        <Box sx={{ p: 1.5, pt: 0 }}>
          <Field helperText={`${t('recruit.intake.settings.chars', { count: draft.length })} · ${t('recruit.intake.settings.promptHint')}`}>
            <Input.TextArea
              autoSize={{ minRows: 12, maxRows: 24 }}
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              aria-label={label}
              style={{ fontFamily: 'monospace', fontSize: 12 }}
            />
          </Field>
          <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 1, mt: 1 }}>
            <Button size="small" disabled={!overridden || api.busy} onClick={() => setAsking(true)}>{t('recruit.intake.settings.resetDefault')}</Button>
            <Button size="small" disabled={!dirty || api.busy} onClick={() => setDraft(stored)}>{t('common.action.cancel')}</Button>
            <Button size="small" type="primary" disabled={!dirty || api.busy} onClick={() => api.save(settingKey, draft)}>{t('common.action.save')}</Button>
          </Box>
        </Box>
      )}
      <ConfirmDialog
        open={asking}
        title={t('recruit.intake.settings.resetTitle')}
        message={t('recruit.intake.settings.resetConfirm', { key: label })}
        confirmText={t('recruit.intake.settings.resetDefault')}
        confirmColor="error"
        onConfirm={() => { setAsking(false); api.reset(settingKey) }}
        onCancel={() => setAsking(false)}
      />
    </Box>
  )
}

// How the short answers and code questions are graded. 0 = by the generation model alone and nothing is sent to TypeSafe
// (the default); 1 = TypeSafe also grades them point by point, only to be compared with the model afterwards (the shadow:
// it changes no score and no recommendation). Switching it on asks first, because it sends the candidates' answers (masked,
// without the resume, the name or the vacancy) to a third party whose data handling terms have to be confirmed.
function GraderMode({ data, api }: { data: ExamSettings; api: SettingsApi }) {
  const { t } = useTranslation()
  const stored = data.values.exam_grader_mode ?? '0'
  const [asking, setAsking] = useState(false)
  const overridden = data.overridden.includes('exam_grader_mode')
  return (
    <Box data-testid="exam-param-exam_grader_mode">
      <Field label={t('recruit.exam.settings.label.exam_grader_mode')} helperText={t('recruit.exam.settings.help.exam_grader_mode')}>
        <Select
          value={stored === '1' ? '1' : '0'}
          disabled={api.busy}
          onChange={(v) => (v === '1' ? setAsking(true) : api.save('exam_grader_mode', '0'))}
          options={[
            { value: '0', label: t('recruit.exam.settings.graderMode.off') },
            { value: '1', label: t('recruit.exam.settings.graderMode.shadow') },
          ]}
        />
      </Field>
      <Box sx={ROW}>
        {overridden && <Tag color="processing">{t('recruit.intake.settings.customized')}</Tag>}
        {overridden && <Button size="small" onClick={() => api.reset('exam_grader_mode')} disabled={api.busy}>{t('recruit.intake.settings.resetDefault')}</Button>}
      </Box>
      <ConfirmDialog
        open={asking}
        title={t('recruit.exam.settings.shadowTitle')}
        message={t('recruit.exam.settings.shadowConfirm')}
        confirmText={t('recruit.exam.settings.shadowOn')}
        confirmColor="error"
        onConfirm={() => { setAsking(false); api.save('exam_grader_mode', '1') }}
        onCancel={() => setAsking(false)}
      />
    </Box>
  )
}

function ExamSettingsBody({ data }: { data: ExamSettings }) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const apply = (next: { data: ExamSettings }) => queryClient.setQueryData(['recruit-settings'], { success: true, data: next.data })
  const save = useMutation({
    mutationFn: (v: { key: ExamSettingKey; value: string }) => examSettingsApi.set(v.key, v.value),
    onSuccess: (r) => { apply(r as { data: ExamSettings }); toast.success(t('recruit.intake.settings.saved')) },
    onError: (err) => { toast.error(errorMessage(t, err, t('recruit.intake.settings.saveFailed'))); queryClient.invalidateQueries({ queryKey: ['recruit-settings'] }) },
  })
  const reset = useMutation({
    mutationFn: (key: ExamSettingKey) => examSettingsApi.reset(key),
    onSuccess: (r) => { apply(r as { data: ExamSettings }); toast.success(t('recruit.intake.settings.resetDone')) },
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.intake.settings.resetFailed'))),
  })
  const api: SettingsApi = { save: (key, value, onRefused) => save.mutate({ key, value }, { onError: onRefused }), reset: (key) => reset.mutate(key), busy: save.isPending || reset.isPending }

  return (
    <Box sx={CARD} data-testid="exam-settings-card">
      <Box sx={CARD_BODY}>
        <Text variant="h6" sx={{ display: 'flex', alignItems: 'center' }}>
          {t('recruit.exam.settings.title')}
          <InfoHint title={t('recruit.exam.settings.thresholdNote')} />
        </Text>
        <Text variant="body2" color="text.secondary">{t('recruit.exam.settings.hint')}</Text>
        <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: '1fr 1fr' }, gap: 2 }}>
          {PARAMS.map((p) => <ParamField key={p.key} def={p} data={data} api={api} />)}
        </Box>
        <Box sx={{ maxWidth: 480 }}>
          <GraderMode data={data} api={api} />
        </Box>
        {data.values.exam_grader_mode === '1' && <Alert type="warning" showIcon title={t('recruit.exam.settings.shadowActive')} />}
        {PROMPTS.map((k) => <PromptEditor key={k} settingKey={k} data={data} api={api} />)}
      </Box>
    </Box>
  )
}

// The settings of the written exam, as a card of the recruitment settings page: the model, the temperatures and token limits of
// the paper writer and of the grader, their prompts, how long a link stays valid, the thresholds of the system's suggestion
// (they are initial values to be set from real papers) and how the answers are graded.
export function ExamSettingsCard() {
  // The same query as the page's own (one request for both). The page shows its loading and its failure, so this card shows
  // itself once there is something to show.
  const { data: res } = useQuery({ queryKey: ['recruit-settings'], queryFn: recruitSettingsApi.get })
  const data = res?.success === true && res.data?.values ? (res.data as unknown as ExamSettings) : undefined
  return data ? <ExamSettingsBody data={data} /> : null
}
