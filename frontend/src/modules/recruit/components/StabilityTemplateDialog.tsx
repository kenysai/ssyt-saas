import { useState } from 'react'
import { Button, Input, Modal, Tooltip } from 'antd'
import {
  ArrowDownOutlined as DownIcon, ArrowUpOutlined as UpIcon, DeleteOutlined as DeleteIcon, PlusOutlined as AddIcon,
  ThunderboltOutlined as SampleIcon,
} from '@ant-design/icons'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, InfoHint, useToast } from '@/components'
import { Box, Text } from '@/ui'
import { SAMPLE_STABILITY_TEMPLATE, teamApi, type ProjectTeam } from '../api'
import { errorMessage } from '../utils'

interface StabilityTemplateDialogProps {
  team: ProjectTeam
  onClose: () => void
}

// The question list HR goes through on the phone with a candidate of this team: edit, reorder, delete, add.
export function StabilityTemplateDialog({ team, onClose }: StabilityTemplateDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [questions, setQuestions] = useState<string[]>(team.stability_template ?? [])
  const [draft, setDraft] = useState('')
  const [confirmSample, setConfirmSample] = useState(false)

  const add = () => {
    const q = draft.trim()
    if (!q) return
    setQuestions((qs) => [...qs, q])
    setDraft('')
  }
  const move = (i: number, delta: number) =>
    setQuestions((qs) => {
      const j = i + delta
      if (j < 0 || j >= qs.length) return qs
      const next = [...qs]
      ;[next[i], next[j]] = [next[j], next[i]]
      return next
    })

  const save = useMutation({
    mutationFn: () => teamApi.update(team.id, { stability_template: questions.map((q) => q.trim()).filter(Boolean) }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['project-teams'] })
      queryClient.invalidateQueries({ queryKey: ['candidates'] })
      toast.success(t('recruit.toast.templateSaved'))
      onClose()
    },
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.toast.saveFailed'))),
  })

  const fillSample = () => {
    if (questions.length) setConfirmSample(true)
    else setQuestions([...SAMPLE_STABILITY_TEMPLATE])
  }

  return (
    <>
      <Modal
        open
        width={800}
        onCancel={onClose}
        title={
          <>
            {t('recruit.dialog.stabilityTemplate')}
            <InfoHint title={t('recruit.dialog.stabilityTemplateHint')} />
            <Text variant="body2" color="text.secondary" sx={{ display: 'block' }}>{t('recruit.label.teamIs', { name: team.name })}</Text>
          </>
        }
        footer={
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 2, width: '100%' }}>
            <Text variant="caption" color="text.secondary" sx={{ pl: 1 }}>{t('recruit.label.questionCount', { count: questions.length })}</Text>
            <Box sx={{ display: 'flex', gap: 1 }}>
              <Button onClick={onClose} disabled={save.isPending}>{t('common.action.cancel')}</Button>
              <Button type="primary" onClick={() => save.mutate()} disabled={save.isPending}>{t('recruit.action.saveTemplate')}</Button>
            </Box>
          </Box>
        }
      >
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, pt: 1 }}>
          {questions.length === 0 && (
            <Text variant="body2" color="text.secondary" align="center" sx={{ py: 2 }}>{t('recruit.message.noQuestions')}</Text>
          )}
          {questions.map((q, i) => (
            // The row's position is its identity here: a question can be edited into a duplicate of another.
            <Box key={i} sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
              <Text variant="caption" sx={{ width: 24 }}>{i + 1}.</Text>
              <Input
                aria-label={t('recruit.label.questionN', { n: i + 1 })}
                style={{ flex: 1 }}
                value={q}
                onChange={(e) => setQuestions((qs) => qs.map((x, j) => (j === i ? e.target.value : x)))}
              />
              <Tooltip title={t('recruit.action.moveUp')}>
                <span>
                  <Button
                    type="text"
                    size="small"
                    icon={<UpIcon aria-hidden />}
                    aria-label={t('recruit.action.moveUp')}
                    disabled={i === 0}
                    onClick={() => move(i, -1)}
                  />
                </span>
              </Tooltip>
              <Tooltip title={t('recruit.action.moveDown')}>
                <span>
                  <Button
                    type="text"
                    size="small"
                    icon={<DownIcon aria-hidden />}
                    aria-label={t('recruit.action.moveDown')}
                    disabled={i === questions.length - 1}
                    onClick={() => move(i, 1)}
                  />
                </span>
              </Tooltip>
              <Tooltip title={t('common.action.delete')}>
                <Button
                  type="text"
                  size="small"
                  danger
                  icon={<DeleteIcon aria-hidden />}
                  aria-label={`${t('common.action.delete')} ${i + 1}`}
                  onClick={() => setQuestions((qs) => qs.filter((_, j) => j !== i))}
                />
              </Tooltip>
            </Box>
          ))}
          <Box sx={{ display: 'flex', gap: 1 }}>
            <Input
              style={{ flex: 1 }}
              placeholder={t('recruit.placeholder.newQuestion')}
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault()
                  add()
                }
              }}
            />
            <Button icon={<AddIcon aria-hidden />} onClick={add} style={{ flexShrink: 0, whiteSpace: 'nowrap' }}>{t('common.action.add')}</Button>
          </Box>
          <Button type="text" size="small" icon={<SampleIcon aria-hidden />} style={{ alignSelf: 'flex-start' }} onClick={fillSample}>{t('recruit.action.fillSample')}</Button>
        </Box>
      </Modal>
      <ConfirmDialog
        open={confirmSample}
        title={t('recruit.dialog.replaceSample')}
        message={t('recruit.dialog.replaceSampleConfirm')}
        confirmText={t('recruit.action.replace')}
        onConfirm={() => {
          setQuestions([...SAMPLE_STABILITY_TEMPLATE])
          setConfirmSample(false)
        }}
        onCancel={() => setConfirmSample(false)}
      />
    </>
  )
}
