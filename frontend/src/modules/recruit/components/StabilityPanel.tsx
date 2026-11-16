import { useEffect, useState } from 'react'
import { Alert, Button, Input } from 'antd'
import { CheckOutlined as CheckIcon, CopyOutlined as CopyIcon, EditOutlined as EditIcon } from '@ant-design/icons'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { Box, Text } from '@/ui'
import palette from '@/theme/palette'
import { candidateApi, type CandidateDetail } from '../api'
import { alignStabilityQA, buildStabilityCopyText, errorMessage } from '../utils'

interface StabilityPanelProps {
  candidate: CandidateDetail
  canEdit: boolean
}

// The phone stability assessment. With a question template on the vacancy's project team it is a list of
// questions with an answer each; without one it is a free text.
export function StabilityPanel({ candidate, canEdit }: StabilityPanelProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const template = candidate.project_team_stability_template ?? []
  const hasTemplate = template.length > 0

  const [editing, setEditing] = useState(false)
  const [qa, setQa] = useState(() => alignStabilityQA(template, candidate.stability_qa))
  const [freeText, setFreeText] = useState(candidate.stability_assessment ?? '')
  const [copied, setCopied] = useState(false)

  // What the server has wins whenever it is not being edited.
  useEffect(() => {
    if (!editing) {
      setQa(alignStabilityQA(template, candidate.stability_qa))
      setFreeText(candidate.stability_assessment ?? '')
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [candidate.stability_assessment, candidate.stability_qa, candidate.project_team_stability_template, editing])

  const save = useMutation({
    mutationFn: () =>
      candidateApi.update(
        candidate.id,
        hasTemplate
          ? { stability_qa: qa.map((row) => ({ question: row.question, answer: row.answer.trim() })) }
          : { stability_assessment: freeText },
      ),
    onSuccess: () => {
      setEditing(false)
      queryClient.invalidateQueries({ queryKey: ['candidates'] })
      queryClient.invalidateQueries({ queryKey: ['candidate-timeline', candidate.id] })
    },
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.toast.saveFailed'))),
  })

  const hasAnyAnswer = hasTemplate ? qa.some((row) => row.answer.trim()) : !!freeText.trim()

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(buildStabilityCopyText(t, candidate, hasTemplate ? qa : null, freeText))
      setCopied(true)
      setTimeout(() => setCopied(false), 1800)
    } catch {
      toast.error(t('recruit.toast.copyFailed'))
    }
  }

  const setAnswer = (i: number, answer: string) => setQa((rows) => rows.map((row, j) => (j === i ? { ...row, answer } : row)))

  const copyText = t(copied ? 'recruit.action.copied' : 'recruit.action.copy')
  const editText = t(hasAnyAnswer ? 'common.action.edit' : 'recruit.action.startQA')

  return (
    <Box sx={{ p: 2, border: '1px solid', borderColor: 'divider', borderRadius: 1 }}>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap', mb: 1.5 }}>
        <Text variant="subtitle2">{t('recruit.drawer.stability')}</Text>
        <Text variant="caption" color="text.secondary" sx={{ flex: 1 }}>
          {hasTemplate
            ? t('recruit.label.stabilityByTemplate', { team: candidate.project_team_name || t('recruit.label.projectTeam') })
            : t('recruit.label.stabilityFreeHint')}
        </Text>
        <Button
          size="small"
          icon={copied ? <CheckIcon aria-hidden /> : <CopyIcon aria-hidden />}
          aria-label={copyText}
          style={copied ? { color: palette.success.main, borderColor: palette.success.main } : undefined}
          onClick={copy}
          disabled={!hasAnyAnswer && !hasTemplate}
        >
          {copyText}
        </Button>
        {canEdit && !editing && (
          <Button size="small" type="primary" icon={<EditIcon aria-hidden />} aria-label={editText} onClick={() => setEditing(true)}>
            {editText}
          </Button>
        )}
      </Box>

      {!editing && hasTemplate && hasAnyAnswer && (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
          {qa.map((row, i) => (
            <Box key={row.question} sx={{ p: 1.25, border: '1px solid', borderColor: 'divider', borderRadius: 1 }}>
              <Text variant="caption" sx={{ fontWeight: 600 }}>{`${i + 1}. ${row.question}`}</Text>
              <Text variant="body2" color={row.answer.trim() ? 'text.primary' : 'text.secondary'} sx={{ mt: 0.5, whiteSpace: 'pre-wrap' }}>
                {row.answer.trim() || t('recruit.label.unanswered')}
              </Text>
            </Box>
          ))}
        </Box>
      )}
      {!editing && hasTemplate && !hasAnyAnswer && (
        <Text variant="body2" color="text.secondary">{t('recruit.message.stabilityTemplateReady', { count: template.length })}</Text>
      )}
      {!editing && !hasTemplate && (
        freeText ? (
          <Text variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>{freeText}</Text>
        ) : (
          <Text variant="body2" color="text.secondary">{t('recruit.message.stabilityNoTemplate')}</Text>
        )
      )}

      {editing && hasTemplate && (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
          {qa.map((row, i) => (
            <Box key={row.question}>
              <Text variant="caption" sx={{ fontWeight: 600 }}>{`${i + 1}. ${row.question}`}</Text>
              <Input.TextArea
                autoSize={{ minRows: 2 }}
                placeholder={t('recruit.placeholder.answer')}
                aria-label={row.question}
                value={row.answer}
                onChange={(e) => setAnswer(i, e.target.value)}
              />
            </Box>
          ))}
        </Box>
      )}
      {editing && !hasTemplate && (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
          <Alert type="info" title={t('recruit.message.stabilityNoTemplateEditing')} />
          <Input.TextArea
            autoSize={{ minRows: 6 }}
            placeholder={t('recruit.placeholder.stabilityFree')}
            aria-label={t('recruit.drawer.stability')}
            value={freeText}
            onChange={(e) => setFreeText(e.target.value)}
          />
        </Box>
      )}
      {editing && (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 1, mt: 1.5 }}>
          <Button onClick={() => setEditing(false)} disabled={save.isPending}>{t('common.action.cancel')}</Button>
          <Button type="primary" onClick={() => save.mutate()} disabled={save.isPending}>{t('common.action.save')}</Button>
        </Box>
      )}
    </Box>
  )
}
