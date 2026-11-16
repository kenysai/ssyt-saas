import { Popover, Progress, Tag } from 'antd'
import { useTranslation } from 'react-i18next'
import type { CandidateListItem } from '../api'
import { readMandatory, readScore } from '../analysis'
import { scoreTone } from '../utils'
import { AnalysisStateChip } from './AnalysisStateChip'
import { Box, Text } from '@/ui'

type Candidate = Pick<
  CandidateListItem,
  'name' | 'ai_match_score' | 'ai_parsed_info' | 'ai_mandatory_check' | 'analysis_status' | 'analysis_started_at' | 'analysis_error'
>

interface AIScoreHoverCardProps {
  candidate: Candidate
  onRetry?: () => void
  retrying?: boolean
}

// The tone of the score as a tag colour: antd has no `info`, only `processing`.
const SCORE_TAG_COLORS: Record<string, string> = { success: 'success', info: 'processing', warning: 'warning', error: 'error', default: 'default' }

// The assessment is read, not clicked: it never takes the pointer, so it closes as soon as the pointer leaves the score.
const PANEL_STYLES = { container: { padding: 0, pointerEvents: 'none' as const } }

function Dimension({ label, value }: { label: string; value: number | null }) {
  return (
    <Box sx={{ flex: 1, bgcolor: 'action.hover', borderRadius: 1, px: 1, py: 0.75 }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between' }}>
        <Text variant="caption" color="text.secondary">{label}</Text>
        <Text variant="caption" sx={{ fontWeight: 600 }}>{value ?? '-'}</Text>
      </Box>
      <Progress percent={value ?? 0} size="small" showInfo={false} style={{ marginTop: 4 }} />
    </Box>
  )
}

function Bullets({ title, color, items }: { title: string; color: string; items: string[] }) {
  if (items.length === 0) return null
  return (
    <Box>
      <Text variant="caption" sx={{ fontWeight: 600, color }}>{title}</Text>
      <Box component="ul" sx={{ m: 0, pl: 2.25, fontSize: 12, lineHeight: 1.4 }}>
        {items.map((x, i) => <li key={i}>{x}</li>)}
      </Box>
    </Box>
  )
}

// A candidate's AI result in the list: the analysis state while it runs or failed, and once scored the score chip, which
// on hover (or keyboard focus) opens the whole assessment: the dimensions, strengths, risks, unmet must-haves and
// the interview advice. Nothing in it is read without a guard (the stored JSON can be empty or of an older shape).
export function AIScoreHoverCard({ candidate, onRetry, retrying }: AIScoreHoverCardProps) {
  const { t } = useTranslation()

  if (candidate.analysis_status !== 'done') {
    return (
      <AnalysisStateChip
        status={candidate.analysis_status}
        score={candidate.ai_match_score}
        startedAt={candidate.analysis_started_at}
        error={candidate.analysis_error}
        onRetry={onRetry}
        retrying={retrying}
      />
    )
  }

  const score = candidate.ai_match_score
  const ai = readScore(candidate.ai_parsed_info)
  const mandatory = readMandatory(candidate.ai_mandatory_check)
  const unmet = mandatory.items.filter((i) => !i.met)

  return (
    <Popover
      trigger={['hover', 'focus']}
      placement="bottom"
      destroyOnHidden
      mouseLeaveDelay={0}
      styles={PANEL_STYLES}
      content={(
        <Box sx={{ width: 420, maxWidth: '92vw', maxHeight: '80vh', overflow: 'auto', p: 2, display: 'flex', flexDirection: 'column', gap: 1.5 }}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <Text variant="subtitle2">{t('recruit.intake.hover.title', { name: candidate.name })}</Text>
            <Tag color={SCORE_TAG_COLORS[scoreTone(score)]}>{t('recruit.intake.hover.overall', { score })}</Tag>
          </Box>
          {ai ? (
            <>
              <Box sx={{ display: 'flex', gap: 1 }}>
                <Dimension label={t('recruit.intake.eval.tech')} value={ai.dimensions.tech_match} />
                <Dimension label={t('recruit.intake.eval.background')} value={ai.dimensions.background_match} />
                <Dimension label={t('recruit.intake.eval.stability')} value={ai.dimensions.stability_match} />
              </Box>
              <Bullets title={t('recruit.intake.eval.advantages')} color="success.main" items={ai.core_advantages.slice(0, 4)} />
              <Bullets title={t('recruit.intake.eval.risks')} color="error.main" items={ai.risk_warnings.slice(0, 3)} />
              {unmet.length > 0 && (
                <Box>
                  <Box sx={{ display: 'flex', justifyContent: 'space-between' }}>
                    <Text variant="caption" sx={{ fontWeight: 600 }} color="error.main">{t('recruit.intake.hover.unmetTitle')}</Text>
                    <Text variant="caption" color="error.main">{t('recruit.intake.hover.unmetCount', { count: unmet.length })}</Text>
                  </Box>
                  {unmet.slice(0, 4).map((it, i) => (
                    <Box key={i} sx={{ border: 1, borderColor: 'error.light', borderRadius: 1, px: 1, py: 0.5, mt: 0.5 }}>
                      <Text variant="caption" component="div">{it.requirement}</Text>
                      {it.evidence && <Text variant="caption" color="text.secondary" component="div">{t('recruit.intake.mandatory.evidence', { text: it.evidence })}</Text>}
                    </Box>
                  ))}
                  {mandatory.summary && <Text variant="caption" color="error.main" component="div" sx={{ mt: 0.5 }}>{mandatory.summary}</Text>}
                </Box>
              )}
              {ai.interview_suggestions && (
                <Box>
                  <Text variant="caption" sx={{ fontWeight: 600 }} color="secondary.main">{t('recruit.intake.eval.suggestions')}</Text>
                  <Text variant="caption" component="div" sx={{ whiteSpace: 'pre-wrap', maxHeight: 176, overflow: 'auto' }}>{ai.interview_suggestions}</Text>
                </Box>
              )}
            </>
          ) : (
            <Text variant="caption" color="text.secondary">{t('recruit.intake.hover.empty')}</Text>
          )}
        </Box>
      )}
    >
      <Tag color={SCORE_TAG_COLORS[scoreTone(score)]} tabIndex={0} style={{ cursor: 'help' }}>{score}</Tag>
    </Popover>
  )
}
