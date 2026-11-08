import { Alert, Box, Button, Chip, LinearProgress, Paper, Typography } from '@mui/material'
import { Table } from 'antd'
import { Text } from '@/ui'
import { AutoAwesome as ScoreIcon } from '@mui/icons-material'
import { useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { candidateApi, type CandidateDetail } from '../api'
import { readMandatory, readScore, readSkills } from '../analysis'
import { useIntakeStream } from '../useIntakeStream'
import { StreamProgress } from './StreamProgress'

function ScoreCard({ label, value, highlight }: { label: string; value: number | null; highlight?: boolean }) {
  return (
    <Paper variant="outlined" sx={{ p: 1.5, flex: 1, borderColor: highlight ? 'primary.main' : undefined, borderWidth: highlight ? 2 : 1 }}>
      <Typography variant="caption" color="text.secondary">{label}</Typography>
      <Typography variant="h5" color={highlight ? 'primary' : 'text.primary'}>{value ?? '-'}<Typography component="span" variant="caption" color="text.secondary"> /100</Typography></Typography>
      <LinearProgress variant="determinate" value={value ?? 0} sx={{ mt: 0.5, height: 5, borderRadius: 3 }} />
    </Paper>
  )
}

function List({ title, color, items, empty }: { title: string; color: string; items: string[]; empty: string }) {
  return (
    <Paper variant="outlined" sx={{ p: 2, flex: 1 }}>
      <Typography variant="subtitle2" sx={{ color, mb: 0.5 }}>{title}</Typography>
      {items.length === 0 ? <Typography variant="body2" color="text.secondary">{empty}</Typography> : (
        <Box component="ul" sx={{ m: 0, pl: 2.5, typography: 'body2' }}>{items.map((x, i) => <li key={i}>{x}</li>)}</Box>
      )}
    </Paper>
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
        <Typography variant="subtitle1" sx={{ fontWeight: 600 }}>{t('recruit.intake.eval.title')}</Typography>
        {canEdit && (
          <Button variant="contained" size="small" startIcon={<ScoreIcon />} onClick={rescore} disabled={state.busy || analyzing}>
            {t(state.busy ? 'recruit.intake.eval.rescoring' : 'recruit.intake.eval.rescore')}
          </Button>
        )}
      </Box>
      {analyzing && <Alert severity="info">{t('recruit.intake.eval.analyzing')}</Alert>}
      {candidate.analysis_status === 'failed' && <Alert severity="error">{t('recruit.intake.eval.failed')}</Alert>}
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

      <Paper variant="outlined" sx={{ p: 2 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', mb: 1 }}>
          <Typography variant="subtitle2">{t('recruit.intake.mandatory.tableTitle')}</Typography>
          {mandatory.items.length > 0
            ? <Chip size="small" variant="outlined" color={mandatory.passed ? 'success' : 'error'} label={t(mandatory.passed ? 'recruit.intake.mandatory.allMet' : 'recruit.intake.mandatory.failed')} />
            : <Typography variant="caption" color="text.secondary">{t('recruit.intake.mandatory.none')}</Typography>}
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
            {mandatory.summary && <Typography variant="body2" sx={{ mt: 1 }} color={mandatory.passed ? 'success.main' : 'error.main'}>{mandatory.summary}</Typography>}
          </>
        ) : (
          <Typography variant="body2" color="text.secondary">{t('recruit.intake.mandatory.noneHint')}</Typography>
        )}
      </Paper>

      <Paper variant="outlined" sx={{ p: 2 }}>
        <Typography variant="subtitle2" sx={{ mb: 0.5 }} color="secondary.main">{t('recruit.intake.eval.suggestions')}</Typography>
        <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>{ai?.interview_suggestions || t('recruit.intake.eval.noSuggestions')}</Typography>
      </Paper>

      {skills.length > 0 && (
        <Paper variant="outlined" sx={{ p: 2 }}>
          <Typography variant="subtitle2" sx={{ mb: 1 }}>{t('recruit.intake.eval.skills')}</Typography>
          <Box sx={{ display: 'flex', gap: 0.75, flexWrap: 'wrap' }}>
            {skills.map((s, i) => <Chip key={i} size="small" label={s.level ? `${s.skill} · ${s.level}` : s.skill} />)}
          </Box>
        </Paper>
      )}
    </Box>
  )
}
