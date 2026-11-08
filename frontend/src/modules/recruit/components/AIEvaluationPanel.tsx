import { Alert, Button, Progress, Table, Tag } from 'antd'
import { ThunderboltOutlined as ScoreIcon } from '@ant-design/icons'
import { useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { candidateApi, type CandidateDetail } from '../api'
import { readMandatory, readScore, readSkills } from '../analysis'
import { useIntakeStream } from '../useIntakeStream'
import { StreamProgress } from './StreamProgress'
import { Box, Text } from '@/ui'

function ScoreCard({ label, value, highlight }: { label: string; value: number | null; highlight?: boolean }) {
  return (
    <Box sx={{ p: 1.5, flex: 1, border: '1px solid', borderColor: highlight ? 'primary.main' : 'divider', borderWidth: highlight ? 2 : 1, borderRadius: 1, bgcolor: 'background.paper' }}>
      <Text variant="caption" color="text.secondary">{label}</Text>
      <Text variant="h5" color={highlight ? 'primary.main' : 'text.primary'}>{value ?? '-'}<Text component="span" variant="caption" color="text.secondary"> /100</Text></Text>
      <Progress percent={value ?? 0} size="small" showInfo={false} style={{ marginTop: 4 }} />
    </Box>
  )
}

function List({ title, color, items, empty }: { title: string; color: string; items: string[]; empty: string }) {
  return (
    <Box sx={{ p: 2, flex: 1, border: '1px solid', borderColor: 'divider', borderRadius: 1, bgcolor: 'background.paper' }}>
      <Text variant="subtitle2" sx={{ color, mb: 0.5 }}>{title}</Text>
      {items.length === 0 ? <Text variant="body2" color="text.secondary">{empty}</Text> : (
        <Box component="ul" sx={{ m: 0, pl: 2.5, fontSize: 13, lineHeight: 1.5 }}>{items.map((x, i) => <li key={i}>{x}</li>)}</Box>
      )}
    </Box>
  )
}

interface AIEvaluationPanelProps {
  candidate: CandidateDetail
  canEdit: boolean
  // When the stream saved a new assessment: the detail is read again.
  onChanged: () => void
}

// The AI assessment of one candidate: the scores, strengths and risks, the verdict on the job's must-have conditions,
// the interview advice and the skills; and the button that scores again. A rescore that fails leaves everything as
// it was (the server writes nothing), and says why.
export function AIEvaluationPanel({ candidate, canEdit, onChanged }: AIEvaluationPanelProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const { state, run } = useIntakeStream()
  const ai = readScore(candidate.ai_parsed_info)
  const mandatory = readMandatory(candidate.ai_mandatory_check)
  const skills = readSkills(candidate.skill_assessment)
  const analyzing = candidate.analysis_status === 'analyzing'

  const rescore = async () => {
    const end = await run((onEvent, signal) => candidateApi.rescoreStream(candidate.id, onEvent, signal))
    if (end.failed) toast.error(t('recruit.intake.eval.rescoreFailed'))
    else toast.success(t('recruit.intake.eval.rescoreDone'))
    onChanged()
    queryClient.invalidateQueries({ queryKey: ['candidates'] })
  }

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
      <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
        <Text variant="subtitle1" sx={{ fontWeight: 600 }}>{t('recruit.intake.eval.title')}</Text>
        {canEdit && (
          <Button type="primary" size="small" icon={<ScoreIcon aria-hidden />} onClick={rescore} disabled={state.busy || analyzing}>
            {t(state.busy ? 'recruit.intake.eval.rescoring' : 'recruit.intake.eval.rescore')}
          </Button>
        )}
      </Box>
      {analyzing && <Alert type="info" title={t('recruit.intake.eval.analyzing')} />}
      {candidate.analysis_status === 'failed' && <Alert type="error" title={t('recruit.intake.eval.failed')} />}
      <StreamProgress kind="rescore" state={state} expectedChars={600} />

      <Box sx={{ display: 'flex', gap: 1.5, flexWrap: 'wrap' }}>
        <ScoreCard label={t('recruit.intake.eval.overall')} value={ai ? ai.total_score : candidate.analysis_status === 'done' ? candidate.ai_match_score : null} highlight />
        <ScoreCard label={t('recruit.intake.eval.techMatch')} value={ai?.dimensions.tech_match ?? null} />
        <ScoreCard label={t('recruit.intake.eval.backgroundMatch')} value={ai?.dimensions.background_match ?? null} />
        <ScoreCard label={t('recruit.intake.eval.stabilityMatch')} value={ai?.dimensions.stability_match ?? null} />
      </Box>

      <Box sx={{ display: 'flex', gap: 1.5, flexWrap: 'wrap' }}>
        <List title={t('recruit.intake.eval.advantages')} color="success.main" items={ai?.core_advantages ?? []} empty={t('recruit.intake.eval.noAdvantages')} />
        <List title={t('recruit.intake.eval.risks')} color="error.main" items={ai?.risk_warnings ?? []} empty={t('recruit.intake.eval.noRisks')} />
      </Box>

      <Box sx={{ p: 2, border: '1px solid', borderColor: 'divider', borderRadius: 1, bgcolor: 'background.paper' }}>
        <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', mb: 1 }}>
          <Text variant="subtitle2">{t('recruit.intake.mandatory.tableTitle')}</Text>
          {mandatory.items.length > 0
            ? <Tag color={mandatory.passed ? 'success' : 'error'}>{t(mandatory.passed ? 'recruit.intake.mandatory.allMet' : 'recruit.intake.mandatory.failed')}</Tag>
            : <Text variant="caption" color="text.secondary">{t('recruit.intake.mandatory.none')}</Text>}
        </Box>
        {mandatory.items.length > 0 ? (
          <>
            <Table
              size="small"
              pagination={false}
              rowKey="key"
              dataSource={mandatory.items.map((it, i) => ({ key: i, ...it }))}
              columns={[
                {
                  title: t('recruit.intake.mandatory.requirement'),
                  dataIndex: 'requirement',
                  onCell: () => ({ style: { verticalAlign: 'top' } }),
                },
                {
                  title: t('recruit.intake.mandatory.verdict'),
                  dataIndex: 'met',
                  width: 90,
                  onCell: () => ({ style: { verticalAlign: 'top' } }),
                  render: (met: boolean) => (
                    <Text variant="inherit" color={met ? 'success.main' : 'error.main'} sx={{ fontWeight: 600 }}>
                      {t(met ? 'recruit.intake.mandatory.met' : 'recruit.intake.mandatory.unmet')}
                    </Text>
                  ),
                },
                {
                  title: t('recruit.intake.mandatory.evidenceColumn'),
                  dataIndex: 'evidence',
                  onCell: () => ({ style: { verticalAlign: 'top' } }),
                  render: (evidence: string) => <Text variant="inherit" color="text.secondary">{evidence || '-'}</Text>,
                },
              ]}
            />
            {mandatory.summary && <Text variant="body2" sx={{ mt: 1 }} color={mandatory.passed ? 'success.main' : 'error.main'}>{mandatory.summary}</Text>}
          </>
        ) : (
          <Text variant="body2" color="text.secondary">{t('recruit.intake.mandatory.noneHint')}</Text>
        )}
      </Box>

      <Box sx={{ p: 2, border: '1px solid', borderColor: 'divider', borderRadius: 1, bgcolor: 'background.paper' }}>
        <Text variant="subtitle2" sx={{ mb: 0.5 }} color="secondary.main">{t('recruit.intake.eval.suggestions')}</Text>
        <Text variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>{ai?.interview_suggestions || t('recruit.intake.eval.noSuggestions')}</Text>
      </Box>

      {skills.length > 0 && (
        <Box sx={{ p: 2, border: '1px solid', borderColor: 'divider', borderRadius: 1, bgcolor: 'background.paper' }}>
          <Text variant="subtitle2" sx={{ mb: 1 }}>{t('recruit.intake.eval.skills')}</Text>
          <Box sx={{ display: 'flex', gap: 0.75, flexWrap: 'wrap' }}>
            {skills.map((s, i) => <Tag key={i}>{s.level ? `${s.skill} · ${s.level}` : s.skill}</Tag>)}
          </Box>
        </Box>
      )}
    </Box>
  )
}
