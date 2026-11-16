import { useLayoutEffect, useRef, type ClipboardEvent, type CSSProperties, type KeyboardEvent } from 'react'
import { Checkbox, Input, Radio } from 'antd'
import type { TextAreaRef } from 'antd/es/input/TextArea'
import { useTranslation } from 'react-i18next'
import { Box, Text } from '@/ui'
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

// The question card: an outlined panel with the question's own number, the answers under it.
const CARD = { p: 2, border: 1, borderColor: 'divider', borderRadius: 1 }
const ANSWER_INDENT = { pl: { sm: 3 } }
const OPTION = { alignItems: 'flex-start' }
// The code box and the strip above it are one control, so only the outer corners are rounded.
const CODE_LANGUAGE = { bgcolor: 'grey.100', px: 1.5, py: 0.5, border: 1, borderBottom: 0, borderColor: 'divider', borderRadius: '4px 4px 0 0' }
const CODE_BOX: CSSProperties = { fontFamily: 'monospace', fontSize: 13, whiteSpace: 'pre', overflowX: 'auto' }

// One question of the paper as the candidate answers it: the text, what it examines, and the way to answer (a choice,
// a text box, a monospace box for code). A code box is a plain text box on purpose: no completion, no bracket pairing
// (the questions are about reading and finding, and a candidate with an IDE would answer a different test). Tab writes
// two spaces; Escape then Tab leaves the box for the keyboard's sake.
export function ExamQuestionInput({ index, question: q, value, onChange, onPaste }: ExamQuestionInputProps) {
  const { t } = useTranslation()
  const escaped = useRef(false)
  const box = useRef<TextAreaRef | null>(null)
  // where the caret goes once the text with the two new spaces is in the box (set before the next key can be typed)
  const caret = useRef<number | null>(null)
  const labelId = `exam-q-${q.id}`
  const text = typeof value === 'string' ? value : ''

  useLayoutEffect(() => {
    const area = box.current?.resizableTextArea?.textArea
    if (caret.current !== null && area) area.setSelectionRange(caret.current, caret.current)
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
    <Box component="section" aria-labelledby={labelId} data-testid="exam-question" sx={CARD}>
      <Box sx={{ display: 'flex', gap: 1, alignItems: 'flex-start', mb: 1.5 }}>
        <Text id={labelId} component="span" sx={{ fontWeight: 600, color: 'primary.main', flexShrink: 0 }}>{index + 1}.</Text>
        <Box sx={{ flex: 1, minWidth: 0 }}>
          <ExamQuestionText text={q.question} />
          <Text variant="caption" color="text.secondary">
            {t('recruit.exam.public.questionMeta', { dimension: dimensionLabel(t, q.dimension), type: questionTypeLabel(t, q.type), score: q.score })}
          </Text>
        </Box>
      </Box>

      {q.type === 'single_choice' && (
        <Box sx={ANSWER_INDENT}>
          <Radio.Group aria-labelledby={labelId} value={typeof value === 'string' ? value : ''} onChange={(e) => onChange(e.target.value)}>
            {(q.options ?? []).map((opt, i) => (
              <Radio key={i} value={optionLetter(i)} style={OPTION}>{opt}</Radio>
            ))}
          </Radio.Group>
        </Box>
      )}

      {q.type === 'multiple_choice' && (
        <Box role="group" aria-labelledby={labelId} sx={{ display: 'flex', flexDirection: 'column', ...ANSWER_INDENT }}>
          {(q.options ?? []).map((opt, i) => {
            const letter = optionLetter(i)
            return (
              <Checkbox
                key={i}
                style={OPTION}
                checked={Array.isArray(value) && value.includes(letter)}
                onChange={() => onChange(toggleLetter(value, letter))}
              >
                {opt}
              </Checkbox>
            )
          })}
        </Box>
      )}

      {q.type === 'short_answer' && (
        <Input.TextArea
          autoSize={{ minRows: 5 }}
          value={text}
          placeholder={t('recruit.exam.public.answerPlaceholder')}
          onChange={(e) => onChange(e.target.value)}
          onPaste={paste}
          aria-labelledby={labelId}
          maxLength={4000}
        />
      )}

      {q.type === 'code' && (
        <Box>
          <Text variant="caption" color="text.secondary" component="div" sx={CODE_LANGUAGE}>
            {q.language || t('recruit.exam.public.codeLanguageDefault')}
          </Text>
          <Input.TextArea
            ref={box}
            autoSize={{ minRows: 8 }}
            value={text}
            placeholder={t('recruit.exam.public.codePlaceholder')}
            onChange={(e) => onChange(e.target.value)}
            onPaste={paste}
            aria-labelledby={labelId}
            maxLength={8000}
            onKeyDown={codeKey}
            spellCheck={false}
            autoCapitalize="off"
            autoCorrect="off"
            style={{ ...CODE_BOX, borderRadius: '0 0 4px 4px' }}
          />
        </Box>
      )}
    </Box>
  )
}
