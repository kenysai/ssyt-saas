import { useState } from 'react'
import { Box, Chip, LinearProgress, Paper, Popper, Typography } from '@mui/material'
import { useTranslation } from 'react-i18next'
import type { CandidateListItem } from '../api'
import { readMandatory, readScore } from '../analysis'
import { scoreTone } from '../utils'
import { AnalysisStateChip } from './AnalysisStateChip'

type Candidate = Pick<
  CandidateListItem,
  'name' | 'ai_match_score' | 'ai_parsed_info' | 'ai_mandatory_check' | 'analysis_status' | 'analysis_started_at' | 'analysis_error'
>

interface AIScoreHoverCardProps {
  candidate: Candidate
  onRetry?: () => void
  retrying?: boolean
}

function Dimension({ label, value }: { label: string; value: number | null }) {
  return (
    <Box sx={{ flex: 1, bgcolor: 'action.hover', borderRadius: 1, px: 1, py: 0.75 }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between' }}>
        <Typography variant="caption" color="text.secondary">{label}</Typography>
        <Typography variant="caption" sx={{ fontWeight: 600 }}>{value ?? '-'}</Typography>
      </Box>
      <LinearProgress variant="determinate" value={value ?? 0} sx={{ mt: 0.5, height: 4, borderRadius: 2 }} />
    </Box>
  )
}

function Bullets({ title, color, items }: { title: string; color: string; items: string[] }) {
  if (items.length === 0) return null
  return (
    <Box>
      <Typography variant="caption" sx={{ fontWeight: 600, color }}>{title}</Typography>
      <Box component="ul" sx={{ m: 0, pl: 2.25, typography: 'caption' }}>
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
  const [anchor, setAnchor] = useState<HTMLElement | null>(null)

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
  const open = (e: React.SyntheticEvent<HTMLElement>) => setAnchor(e.currentTarget)
  const close = () => setAnchor(null)

  return (
    <>
      <Chip
        size="small"
        variant="outlined"
        color={scoreTone(score)}
        label={score}
        onMouseEnter={open}
        onMouseLeave={close}
        onFocus={open}
        onBlur={close}
        tabIndex={0}
        sx={{ cursor: 'help' }}
      />
      <Popper open={!!anchor} anchorEl={anchor} placement="bottom" sx={{ zIndex: (th) => th.zIndex.tooltip, pointerEvents: 'none' }}
        modifiers={[{ name: 'flip', enabled: true }, { name: 'preventOverflow', options: { padding: 8 } }, { name: 'offset', options: { offset: [0, 8] } }]}>
        <Paper elevation={8} sx={{ width: 420, maxWidth: '92vw', maxHeight: '80vh', overflow: 'auto', p: 2, display: 'flex', flexDirection: 'column', gap: 1.5 }}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <Typography variant="subtitle2">{t('recruit.intake.hover.title', { name: candidate.name })}</Typography>
            <Chip size="small" variant="outlined" color={scoreTone(score)} label={t('recruit.intake.hover.overall', { score })} />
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
                    <Typography variant="caption" sx={{ fontWeight: 600 }} color="error.main">{t('recruit.intake.hover.unmetTitle')}</Typography>
                    <Typography variant="caption" color="error.main">{t('recruit.intake.hover.unmetCount', { count: unmet.length })}</Typography>
                  </Box>
                  {unmet.slice(0, 4).map((it, i) => (
                    <Box key={i} sx={{ border: 1, borderColor: 'error.light', borderRadius: 1, px: 1, py: 0.5, mt: 0.5 }}>
                      <Typography variant="caption" component="div">{it.requirement}</Typography>
                      {it.evidence && <Typography variant="caption" color="text.secondary" component="div">{t('recruit.intake.mandatory.evidence', { text: it.evidence })}</Typography>}
                    </Box>
                  ))}
                  {mandatory.summary && <Typography variant="caption" color="error.main" component="div" sx={{ mt: 0.5 }}>{mandatory.summary}</Typography>}
                </Box>
              )}
              {ai.interview_suggestions && (
                <Box>
                  <Typography variant="caption" sx={{ fontWeight: 600 }} color="secondary.main">{t('recruit.intake.eval.suggestions')}</Typography>
                  <Typography variant="caption" component="div" sx={{ whiteSpace: 'pre-wrap', maxHeight: 176, overflow: 'auto' }}>{ai.interview_suggestions}</Typography>
                </Box>
              )}
            </>
          ) : (
            <Typography variant="caption" color="text.secondary">{t('recruit.intake.hover.empty')}</Typography>
          )}
        </Paper>
      </Popper>
    </>
  )
}
