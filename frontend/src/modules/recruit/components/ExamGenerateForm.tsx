import { useState } from 'react'
import { Box, Button, FormHelperText, MenuItem, Paper, TextField, Typography } from '@mui/material'
import { AutoAwesome as GenerateIcon } from '@mui/icons-material'
import { useTranslation } from 'react-i18next'
import { DEFAULT_EXAM_FORM, EXAM_DIFFICULTIES, type GenerateExamRequest } from '../examApi'
import { EXAM_COUNT_MAX, EXAM_TIME_MAX, EXAM_TOTAL_MAX, difficultyLabel, examFormErrors, type ExamFormText } from '../examUtils'

interface ExamGenerateFormProps {
  busy: boolean
  disabled?: boolean // the viewer may not edit
  onGenerate: (req: GenerateExamRequest) => void
}

const COUNTS = ['single_choice', 'multiple_choice', 'short_answer', 'code'] as const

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
    <Paper variant="outlined" sx={{ p: 2, bgcolor: 'grey.50' }} component="section" aria-label={t('recruit.exam.form.title')}>
      <Typography variant="subtitle2" sx={{ mb: 1.5 }}>{t('recruit.exam.form.title')}</Typography>
      <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'flex-start', gap: 1.5 }}>
        <TextField select size="small" label={t('recruit.exam.form.difficulty')} value={difficulty} onChange={(e) => setDifficulty(e.target.value)} disabled={busy || disabled} sx={{ minWidth: 110 }}>
          {EXAM_DIFFICULTIES.map((d) => <MenuItem key={d} value={d}>{difficultyLabel(t, d)}</MenuItem>)}
        </TextField>
        {COUNTS.map((k) => (
          <TextField
            key={k}
            size="small"
            type="number"
            label={t(`recruit.exam.type.${k}`)}
            value={text[k]}
            onChange={set(k)}
            disabled={busy || disabled}
            error={!!errors[k] || !!errors.total}
            slotProps={{ htmlInput: { min: 0, max: EXAM_COUNT_MAX[k], step: 1 } }}
            sx={{ width: 90 }}
          />
        ))}
        <TextField
          size="small"
          type="number"
          label={t('recruit.exam.form.timeLimit')}
          value={text.time_limit_minutes}
          onChange={set('time_limit_minutes')}
          disabled={busy || disabled}
          error={!!errors.time_limit_minutes}
          slotProps={{ htmlInput: { min: 0, max: EXAM_TIME_MAX, step: 5 } }}
          sx={{ width: 160 }}
        />
        <Button variant="contained" startIcon={<GenerateIcon />} onClick={submit} disabled={busy || disabled || invalid} sx={{ height: 40 }}>
          {busy ? t('recruit.exam.form.generating') : t('recruit.exam.form.generate')}
        </Button>
      </Box>
      <FormHelperText error={invalid} sx={{ mt: 1 }}>
        {errors.total
          ? t('recruit.exam.form.totalTooMany', { max: EXAM_TOTAL_MAX })
          : invalid
            ? t('recruit.exam.form.rangeHint')
            : allZero
              ? t('recruit.exam.form.allZeroHint')
              : t('recruit.exam.form.timeLimitHint')}
      </FormHelperText>
    </Paper>
  )
}
