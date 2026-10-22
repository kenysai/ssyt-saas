import type { ReactNode } from 'react'
import { Box, Chip, Paper, Typography } from '@mui/material'
import {
  AutoAwesome as SparkleIcon, BusinessCenter as WorkIcon, FactCheck as ProjectIcon, LightbulbOutlined as BulbIcon, School as SchoolIcon,
} from '@mui/icons-material'
import { useTranslation } from 'react-i18next'
import type { FeedbackView } from '../api'
import { aiEvaluationParts, asArray, asRecord, asText, textList } from '../interviewUtils'
import { formatDateTime } from '../utils'

// What the interviewer reads about the candidate before answering. The sections are whatever the resume parsing
// stored, so each one is read defensively: what is missing or has another shape is left out.

function Section({ icon, title, children }: { icon: ReactNode; title: string; children: ReactNode }) {
  return (
    <Box sx={{ mb: 3 }}>
      <Typography variant="caption" color="text.secondary" sx={{ fontWeight: 600, display: 'flex', alignItems: 'center', gap: 0.75, mb: 1 }}>
        {icon} {title}
      </Typography>
      {children}
    </Box>
  )
}

function ScoreChip({ label, value }: { label: string; value: number | null }) {
  if (value == null) return null
  return (
    <Box sx={{ textAlign: 'center', bgcolor: 'action.hover', borderRadius: 2, py: 0.75 }}>
      <Typography sx={{ fontWeight: 700 }}>{value}</Typography>
      <Typography variant="caption" color="text.secondary">{label}</Typography>
    </Box>
  )
}

export function FeedbackBackground({ view }: { view: FeedbackView }) {
  const { t } = useTranslation()
  const education = asRecord(view.education)
  const history = asArray(education.history).map(asRecord)
  const work = asArray(view.work_experience).map(asRecord)
  const projects = asArray(view.project_experience).map(asRecord)
  const questions = asArray(view.interview_questions)
    .map((q) => (typeof q === 'string' ? q : asText(asRecord(q).question)))
    .filter(Boolean)
  const ai = aiEvaluationParts(view.ai_evaluation)
  const degree = asText(education.highest_degree)

  return (
    <>
      <Paper variant="outlined" sx={{ p: 2, mb: 2, bgcolor: 'action.hover' }}>
        <Box sx={{ display: 'flex', alignItems: 'baseline', gap: 1.5, flexWrap: 'wrap', mb: 0.5 }}>
          <Typography variant="h6">{view.candidate_name}</Typography>
          <Typography variant="body2" color="text.secondary">
            {t('recruit.label.feedbackRound', { round: view.round_number, time: formatDateTime(view.appointment_time) })}
          </Typography>
        </Box>
        <Typography variant="body2" color="text.secondary" sx={{ display: 'flex', flexWrap: 'wrap', columnGap: 2, rowGap: 0.5 }}>
          {view.job_title && (
            <span>
              {t('recruit.label.feedbackJob', { job: view.job_title })}
              {view.project_team_name && ` · ${view.project_team_name}`}
            </span>
          )}
          {view.base_city && <span>{t('recruit.label.feedbackBase', { city: view.base_city })}</span>}
          {view.years_of_experience != null && <span>{t('recruit.label.feedbackYears', { count: view.years_of_experience })}</span>}
          {degree && <span>{t('recruit.label.feedbackDegree', { degree })}</span>}
        </Typography>
      </Paper>

      {ai && (
        <Paper variant="outlined" sx={{ p: 2, mb: 2 }} aria-label={t('recruit.label.aiSummary')} role="region">
          <Typography variant="subtitle2" sx={{ display: 'flex', alignItems: 'center', gap: 0.75, mb: 1.5 }}>
            <SparkleIcon fontSize="small" color="primary" /> {t('recruit.label.aiSummary')}
          </Typography>
          <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(4, 1fr)', gap: 1, mb: 1.5 }}>
            <ScoreChip label={t('recruit.label.aiOverall')} value={ai.total} />
            <ScoreChip label={t('recruit.label.aiTech')} value={ai.tech} />
            <ScoreChip label={t('recruit.label.aiBackground')} value={ai.background} />
            <ScoreChip label={t('recruit.label.aiStability')} value={ai.stability} />
          </Box>
          {ai.advantages.length > 0 && (
            <Box sx={{ mb: 1 }}>
              <Typography variant="caption" color="text.secondary" sx={{ fontWeight: 600 }}>{t('recruit.label.aiAdvantages')}</Typography>
              <Box component="ul" sx={{ m: 0, mt: 0.5, pl: 2.5, typography: 'body2' }}>
                {ai.advantages.map((x, i) => <li key={i}>{x}</li>)}
              </Box>
            </Box>
          )}
          {ai.suggestions.length > 0 && (
            <Box sx={{ pt: 1, borderTop: 1, borderColor: 'divider' }}>
              <Typography variant="caption" color="text.secondary" sx={{ fontWeight: 600 }}>{t('recruit.label.aiSuggestions')}</Typography>
              {ai.suggestions.map((x, i) => <Typography key={i} variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>{x}</Typography>)}
            </Box>
          )}
        </Paper>
      )}

      {history.length > 0 && (
        <Section icon={<SchoolIcon sx={{ fontSize: 16 }} />} title={t('recruit.label.sectionEducation')}>
          {history.map((e, i) => (
            <Typography key={i} variant="body2" sx={{ display: 'flex', flexWrap: 'wrap', columnGap: 1, mb: 0.5 }}>
              <Typography component="span" variant="caption" color="text.secondary">{asText(e.period) || '-'}</Typography>
              <b>{asText(e.school) || '-'}</b>
              {asText(e.degree) && <span>· {asText(e.degree)}</span>}
              {asText(e.major) && <span>· {asText(e.major)}</span>}
            </Typography>
          ))}
        </Section>
      )}

      {work.length > 0 && (
        <Section icon={<WorkIcon sx={{ fontSize: 16 }} />} title={t('recruit.label.sectionWork')}>
          {work.map((w, i) => (
            <Box key={i} sx={{ mb: 1.5 }}>
              <Typography variant="caption" color="text.secondary" component="div">{asText(w.period) || '-'}</Typography>
              <Typography variant="body2" sx={{ fontWeight: 600 }}>
                {asText(w.company) || '-'}
                {asText(w.title) && <Typography component="span" variant="body2" color="text.secondary"> · {asText(w.title)}</Typography>}
              </Typography>
              {asText(w.duties) && <Typography variant="body2" color="text.secondary" sx={{ whiteSpace: 'pre-wrap' }}>{asText(w.duties)}</Typography>}
            </Box>
          ))}
        </Section>
      )}

      {projects.length > 0 && (
        <Section icon={<ProjectIcon sx={{ fontSize: 16 }} />} title={t('recruit.label.sectionProjects')}>
          {projects.map((p, i) => (
            <Paper key={i} variant="outlined" sx={{ p: 1.5, mb: 1 }}>
              <Box sx={{ display: 'flex', justifyContent: 'space-between', gap: 1, flexWrap: 'wrap' }}>
                <Typography variant="body2" sx={{ fontWeight: 600 }}>{asText(p.name) || t('recruit.label.projectN', { n: i + 1 })}</Typography>
                {asText(p.period) && <Typography variant="caption" color="text.secondary">{asText(p.period)}</Typography>}
              </Box>
              {asText(p.description) && (
                <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>{t('recruit.label.projectDescription', { text: asText(p.description) })}</Typography>
              )}
              {asText(p.responsibilities) && (
                <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5, whiteSpace: 'pre-wrap' }}>
                  {t('recruit.label.projectResponsibilities', { text: asText(p.responsibilities) })}
                </Typography>
              )}
              {textList(p.tech_stack).length > 0 && (
                <Box sx={{ mt: 1, display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
                  {textList(p.tech_stack).map((s, k) => <Chip key={k} size="small" variant="outlined" label={s} />)}
                </Box>
              )}
            </Paper>
          ))}
        </Section>
      )}

      {questions.length > 0 && (
        <Paper variant="outlined" sx={{ p: 2, mb: 3 }}>
          <Typography variant="subtitle2" sx={{ display: 'flex', alignItems: 'center', gap: 0.75 }}>
            <BulbIcon fontSize="small" color="primary" /> {t('recruit.label.aiQuestions')}
          </Typography>
          <Typography variant="caption" color="text.secondary" component="div" sx={{ mb: 1 }}>{t('recruit.label.aiQuestionsHint')}</Typography>
          <Box component="ol" sx={{ m: 0, pl: 2.5, typography: 'body2' }}>
            {questions.map((q, i) => <li key={i}>{q}</li>)}
          </Box>
        </Paper>
      )}
    </>
  )
}
