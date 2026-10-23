import { useLayoutEffect, useRef, type ClipboardEvent, type KeyboardEvent } from 'react'
import { Box, Checkbox, FormControlLabel, Paper, Radio, RadioGroup, TextField, Typography } from '@mui/material'
import { useTranslation } from 'react-i18next'
import type { ExamAnswer, ExamPublicQuestion } from '../examApi'
import { dimensionLabel, optionLetter, questionTypeLabel, toggleLetter } from '../examUtils'
import { ExamQuestionText } from './ExamQuestionText'

interface ExamQuestionInputProps {
  index: number
  question: ExamPublicQuestion
  value: ExamAnswer | undefined
  onChange: (value: ExamAnswer) => void
  // a paste into a text box: how many characters it had
  onPaste: (length: number) => void
}

const TAB = '  '

// One question of the paper as the candidate answers it: the text, what it examines, and the way to answer (a choice,
// a text box, a monospace box for code). A code box is a plain text box on purpose: no completion, no bracket pairing
// (the questions are about reading and finding, and a candidate with an IDE would answer a different test). Tab writes
// two spaces; Escape then Tab leaves the box for the keyboard's sake.
export function ExamQuestionInput({ index, question: q, value, onChange, onPaste }: ExamQuestionInputProps) {
  const { t } = useTranslation()
  const escaped = useRef(false)
  const box = useRef<HTMLTextAreaElement | null>(null)
  // where the caret goes once the text with the two new spaces is in the box (set before the next key can be typed)
  const caret = useRef<number | null>(null)
  const labelId = `exam-q-${q.id}`
  const text = typeof value === 'string' ? value : ''

  useLayoutEffect(() => {
    if (caret.current !== null && box.current) box.current.setSelectionRange(caret.current, caret.current)
    caret.current = null
  }, [text])

  const paste = (e: ClipboardEvent) => onPaste(e.clipboardData.getData('text').length)
  const codeKey = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Escape') {
      escaped.current = true
      return
    }
    if (e.key === 'Tab' && !e.shiftKey && !escaped.current) {
      e.preventDefault()
      const { selectionStart: from, selectionEnd: to } = e.currentTarget
      caret.current = from + TAB.length
      onChange(text.slice(0, from) + TAB + text.slice(to))
      return
    }
    escaped.current = false
  }

  return (
    <Paper variant="outlined" component="section" aria-labelledby={labelId} data-testid="exam-question" sx={{ p: 2 }}>
      <Box sx={{ display: 'flex', gap: 1, alignItems: 'flex-start', mb: 1.5 }}>
        <Typography id={labelId} component="span" sx={{ fontWeight: 600, color: 'primary.main', flexShrink: 0 }}>{index + 1}.</Typography>
        <Box sx={{ flex: 1, minWidth: 0 }}>
          <ExamQuestionText text={q.question} />
          <Typography variant="caption" color="text.secondary">
            {t('recruit.exam.public.questionMeta', { dimension: dimensionLabel(t, q.dimension), type: questionTypeLabel(t, q.type), score: q.score })}
          </Typography>
        </Box>
      </Box>

      {q.type === 'single_choice' && (
        <RadioGroup aria-labelledby={labelId} value={typeof value === 'string' ? value : ''} onChange={(_, v) => onChange(v)} sx={{ pl: { sm: 3 } }}>
          {(q.options ?? []).map((opt, i) => (
            <FormControlLabel key={i} value={optionLetter(i)} control={<Radio />} label={opt} sx={{ alignItems: 'flex-start', '& .MuiRadio-root': { pt: 0.75 } }} />
          ))}
        </RadioGroup>
      )}

      {q.type === 'multiple_choice' && (
        <Box role="group" aria-labelledby={labelId} sx={{ display: 'flex', flexDirection: 'column', pl: { sm: 3 } }}>
          {(q.options ?? []).map((opt, i) => {
            const letter = optionLetter(i)
            return (
              <FormControlLabel
                key={i}
                control={<Checkbox checked={Array.isArray(value) && value.includes(letter)} onChange={() => onChange(toggleLetter(value, letter))} />}
                label={opt}
                sx={{ alignItems: 'flex-start', '& .MuiCheckbox-root': { pt: 0.75 } }}
              />
            )
          })}
        </Box>
      )}

      {q.type === 'short_answer' && (
        <TextField
          fullWidth
          multiline
          minRows={5}
          value={text}
          placeholder={t('recruit.exam.public.answerPlaceholder')}
          onChange={(e) => onChange(e.target.value)}
          onPaste={paste}
          slotProps={{ htmlInput: { 'aria-labelledby': labelId, maxLength: 4000 } }}
        />
      )}

      {q.type === 'code' && (
        <Box>
          <Typography variant="caption" color="text.secondary" component="div" sx={{ bgcolor: 'grey.100', px: 1.5, py: 0.5, border: 1, borderBottom: 0, borderColor: 'divider', borderRadius: '4px 4px 0 0' }}>
            {q.language || t('recruit.exam.public.codeLanguageDefault')}
          </Typography>
          <TextField
            fullWidth
            multiline
            minRows={8}
            value={text}
            placeholder={t('recruit.exam.public.codePlaceholder')}
            onChange={(e) => onChange(e.target.value)}
            onPaste={paste}
            slotProps={{
              htmlInput: { 'aria-labelledby': labelId, maxLength: 8000, onKeyDown: codeKey, ref: box, spellCheck: false, autoCapitalize: 'off', autoCorrect: 'off', style: { fontFamily: 'monospace', fontSize: 13, whiteSpace: 'pre', overflowX: 'auto' } },
              input: { sx: { borderRadius: '0 0 4px 4px' } },
            }}
          />
        </Box>
      )}
    </Paper>
  )
}
