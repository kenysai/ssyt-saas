import { useState } from 'react'
import { Button, Input, Select } from 'antd'
import { ThunderboltOutlined } from '@ant-design/icons'
import { useTranslation } from 'react-i18next'
import { Box, Field, Text } from '@/ui'
import { DEFAULT_EXAM_FORM, EXAM_DIFFICULTIES, type GenerateExamRequest } from '../examApi'
import { EXAM_COUNT_MAX, EXAM_TIME_MAX, EXAM_TOTAL_MAX, difficultyLabel, examFormErrors, type ExamFormText } from '../examUtils'

interface ExamGenerateFormProps {
  busy: boolean
  disabled?: boolean // the viewer may not edit
  onGenerate: (req: GenerateExamRequest) => void
}

const COUNTS = ['single_choice', 'multiple_choice', 'short_answer', 'code'] as const

// The outlined panel of the form: same grey surface, hairline border and radius the Paper had.
const PANEL = { p: 2, bgcolor: 'grey.50', border: '1px solid', borderColor: 'divider', borderRadius: 1 } as const
const ROW = { display: 'flex', flexWrap: 'wrap', alignItems: 'flex-start', gap: 1.5 } as const

// The form that asks for a new paper: the difficulty, how many questions of each kind and the time limit (0 = the AI
// suggests one). The defaults are rims' (a medium paper of 3 single choices, 4 short answers and 1 code question).
export function ExamGenerateForm({ busy, disabled, onGenerate }: ExamGenerateFormProps) {
  const { t } = useTranslation()
  const [difficulty, setDifficulty] = useState<string>(DEFAULT_EXAM_FORM.difficulty)
  const [text, setText] = useState<ExamFormText>({
    single_choice: String(DEFAULT_EXAM_FORM.single_choice), multiple_choice: String(DEFAULT_EXAM_FORM.multiple_choice),
    short_answer: String(DEFAULT_EXAM_FORM.short_answer), code: String(DEFAULT_EXAM_FORM.code), time_limit_minutes: String(DEFAULT_EXAM_FORM.time_limit_minutes),
  })
  const errors = examFormErrors(text)
  const invalid = Object.keys(errors).length > 0
  const allZero = COUNTS.every((k) => text[k].trim() === '0')
  const set = (k: keyof ExamFormText) => (e: { target: { value: string } }) => setText((s) => ({ ...s, [k]: e.target.value }))

  const submit = () => {
    if (invalid || busy || disabled) return
    onGenerate({
      difficulty, single_choice: Number(text.single_choice), multiple_choice: Number(text.multiple_choice), short_answer: Number(text.short_answer),
      code: Number(text.code), time_limit_minutes: Number(text.time_limit_minutes),
    })
  }

  return (
    <Box sx={PANEL} component="section" aria-label={t('recruit.exam.form.title')}>
      <Text variant="subtitle2" sx={{ mb: 1.5, display: 'block' }}>{t('recruit.exam.form.title')}</Text>
      <Box sx={ROW}>
        <Field label={t('recruit.exam.form.difficulty')} sx={{ minWidth: 110 }}>
          <Select
            value={difficulty}
            onChange={setDifficulty}
            disabled={busy || disabled}
            options={EXAM_DIFFICULTIES.map((d) => ({ value: d, label: difficultyLabel(t, d) }))}
          />
        </Field>
        {COUNTS.map((k) => (
          <Field key={k} label={t(`recruit.exam.type.${k}`)} error={!!errors[k] || !!errors.total} sx={{ width: 90 }}>
            <Input
              type="number"
              value={text[k]}
              onChange={set(k)}
              disabled={busy || disabled}
              min={0}
              max={EXAM_COUNT_MAX[k]}
              step={1}
            />
          </Field>
        ))}
        <Field label={t('recruit.exam.form.timeLimit')} error={!!errors.time_limit_minutes} sx={{ width: 160 }}>
          <Input
            type="number"
            value={text.time_limit_minutes}
            onChange={set('time_limit_minutes')}
            disabled={busy || disabled}
            min={0}
            max={EXAM_TIME_MAX}
            step={5}
          />
        </Field>
        <Button type="primary" icon={<ThunderboltOutlined aria-hidden />} onClick={submit} disabled={busy || disabled || invalid} style={{ height: 40 }}>
          {busy ? t('recruit.exam.form.generating') : t('recruit.exam.form.generate')}
        </Button>
      </Box>
      <Text variant="caption" sx={{ display: 'block', mt: 1, color: invalid ? 'error.main' : 'text.secondary' }}>
        {errors.total
          ? t('recruit.exam.form.totalTooMany', { max: EXAM_TOTAL_MAX })
          : invalid
            ? t('recruit.exam.form.rangeHint')
            : allZero
              ? t('recruit.exam.form.allZeroHint')
              : t('recruit.exam.form.timeLimitHint')}
      </Text>
    </Box>
  )
}
