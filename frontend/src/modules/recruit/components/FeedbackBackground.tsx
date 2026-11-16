import type { ReactNode } from 'react'
import { Tag } from 'antd'
import {
  ThunderboltOutlined as SparkleIcon, ContainerOutlined as WorkHistoryIcon, ProjectOutlined as ProjectIcon, BulbOutlined as BulbIcon,
  ReadOutlined as SchoolIcon,
} from '@ant-design/icons'
import { useTranslation } from 'react-i18next'
import type { FeedbackView } from '../api'
import { aiEvaluationParts, asArray, asRecord, asText, textList } from '../interviewUtils'
import { formatDateTime } from '../utils'
import palette from '@/theme/palette'
import { Box, Text } from '@/ui'

// What the interviewer reads about the candidate before answering. The sections are whatever the resume parsing
// stored, so each one is read defensively: what is missing or has another shape is left out.

function Section({ icon, title, children }: { icon: ReactNode; title: string; children: ReactNode }) {
  return (
    <Box sx={{ mb: 3 }}>
      <Text variant="caption" color="text.secondary" sx={{ fontWeight: 600, display: 'flex', alignItems: 'center', gap: 0.75, mb: 1 }}>
        {icon} {title}
      </Text>
      {children}
    </Box>
  )
}

function ScoreChip({ label, value }: { label: string; value: number | null }) {
  if (value == null) return null
  return (
    <Box sx={{ textAlign: 'center', bgcolor: 'action.hover', borderRadius: 2, py: 0.75 }}>
      <Text sx={{ fontWeight: 700 }}>{value}</Text>
      <Text variant="caption" color="text.secondary">{label}</Text>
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
  // The Base地 of the candidate: the dictionary's name when the server sends one (浙江 / 杭州), else the typed city.
  const baseCity = view.district_name || view.base_city

  return (
    <>
      <Box sx={{ p: 2, mb: 2, bgcolor: 'action.hover', border: '1px solid', borderColor: 'divider', borderRadius: 1 }}>
        <Box sx={{ display: 'flex', alignItems: 'baseline', gap: 1.5, flexWrap: 'wrap', mb: 0.5 }}>
          <Text variant="h6">{view.candidate_name}</Text>
          <Text variant="body2" color="text.secondary">
            {t('recruit.label.feedbackRound', { round: view.round_number, time: formatDateTime(view.appointment_time) })}
          </Text>
        </Box>
        <Text variant="body2" color="text.secondary" sx={{ display: 'flex', flexWrap: 'wrap', columnGap: 2, rowGap: 0.5 }}>
          {view.job_title && (
            <span>
              {t('recruit.label.feedbackJob', { job: view.job_title })}
              {view.project_team_name && ` · ${view.project_team_name}`}
            </span>
          )}
          {baseCity && <span>{t('recruit.label.feedbackBase', { city: baseCity })}</span>}
          {view.years_of_experience != null && <span>{t('recruit.label.feedbackYears', { count: view.years_of_experience })}</span>}
          {degree && <span>{t('recruit.label.feedbackDegree', { degree })}</span>}
        </Text>
      </Box>

      {ai && (
        <Box sx={{ p: 2, mb: 2, border: '1px solid', borderColor: 'divider', borderRadius: 1, bgcolor: 'background.paper' }} aria-label={t('recruit.label.aiSummary')} role="region">
          <Text variant="subtitle2" sx={{ display: 'flex', alignItems: 'center', gap: 0.75, mb: 1.5 }}>
            <SparkleIcon style={{ fontSize: 14, color: palette.primary.main }} aria-hidden /> {t('recruit.label.aiSummary')}
          </Text>
          <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(4, 1fr)', gap: 1, mb: 1.5 }}>
            <ScoreChip label={t('recruit.label.aiOverall')} value={ai.total} />
            <ScoreChip label={t('recruit.label.aiTech')} value={ai.tech} />
            <ScoreChip label={t('recruit.label.aiBackground')} value={ai.background} />
            <ScoreChip label={t('recruit.label.aiStability')} value={ai.stability} />
          </Box>
          {ai.advantages.length > 0 && (
            <Box sx={{ mb: 1 }}>
              <Text variant="caption" color="text.secondary" sx={{ fontWeight: 600 }}>{t('recruit.label.aiAdvantages')}</Text>
              <Box component="ul" sx={{ m: 0, mt: 0.5, pl: 2.5, fontSize: 13, lineHeight: 1.5 }}>
                {ai.advantages.map((x, i) => <li key={i}>{x}</li>)}
              </Box>
            </Box>
          )}
          {ai.suggestions.length > 0 && (
            <Box sx={{ pt: 1, borderTop: 1, borderColor: 'divider' }}>
              <Text variant="caption" color="text.secondary" sx={{ fontWeight: 600 }}>{t('recruit.label.aiSuggestions')}</Text>
              {ai.suggestions.map((x, i) => <Text key={i} variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>{x}</Text>)}
            </Box>
          )}
        </Box>
      )}

      {history.length > 0 && (
        <Section icon={<SchoolIcon style={{ fontSize: 16 }} aria-hidden />} title={t('recruit.label.sectionEducation')}>
          {history.map((e, i) => (
            <Text key={i} variant="body2" sx={{ display: 'flex', flexWrap: 'wrap', columnGap: 1, mb: 0.5 }}>
              <Text component="span" variant="caption" color="text.secondary">{asText(e.period) || '-'}</Text>
              <b>{asText(e.school) || '-'}</b>
              {asText(e.degree) && <span>· {asText(e.degree)}</span>}
              {asText(e.major) && <span>· {asText(e.major)}</span>}
            </Text>
          ))}
        </Section>
      )}

      {work.length > 0 && (
        <Section icon={<WorkHistoryIcon style={{ fontSize: 16 }} aria-hidden />} title={t('recruit.label.sectionWork')}>
          {work.map((w, i) => (
            <Box key={i} sx={{ mb: 1.5 }}>
              <Text variant="caption" color="text.secondary" component="div">{asText(w.period) || '-'}</Text>
              <Text variant="body2" sx={{ fontWeight: 600 }}>
                {asText(w.company) || '-'}
                {asText(w.title) && <Text component="span" variant="body2" color="text.secondary"> · {asText(w.title)}</Text>}
              </Text>
              {asText(w.duties) && <Text variant="body2" color="text.secondary" sx={{ whiteSpace: 'pre-wrap' }}>{asText(w.duties)}</Text>}
            </Box>
          ))}
        </Section>
      )}

      {projects.length > 0 && (
        <Section icon={<ProjectIcon style={{ fontSize: 16 }} aria-hidden />} title={t('recruit.label.sectionProjects')}>
          {projects.map((p, i) => (
            <Box key={i} sx={{ p: 1.5, mb: 1, border: '1px solid', borderColor: 'divider', borderRadius: 1, bgcolor: 'background.paper' }}>
              <Box sx={{ display: 'flex', justifyContent: 'space-between', gap: 1, flexWrap: 'wrap' }}>
                <Text variant="body2" sx={{ fontWeight: 600 }}>{asText(p.name) || t('recruit.label.projectN', { n: i + 1 })}</Text>
                {asText(p.period) && <Text variant="caption" color="text.secondary">{asText(p.period)}</Text>}
              </Box>
              {asText(p.description) && (
                <Text variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>{t('recruit.label.projectDescription', { text: asText(p.description) })}</Text>
              )}
              {asText(p.responsibilities) && (
                <Text variant="body2" color="text.secondary" sx={{ mt: 0.5, whiteSpace: 'pre-wrap' }}>
                  {t('recruit.label.projectResponsibilities', { text: asText(p.responsibilities) })}
                </Text>
              )}
              {textList(p.tech_stack).length > 0 && (
                <Box sx={{ mt: 1, display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
                  {textList(p.tech_stack).map((s, k) => <Tag key={k}>{s}</Tag>)}
                </Box>
              )}
            </Box>
          ))}
        </Section>
      )}

      {questions.length > 0 && (
        <Box sx={{ p: 2, mb: 3, border: '1px solid', borderColor: 'divider', borderRadius: 1, bgcolor: 'background.paper' }}>
          <Text variant="subtitle2" sx={{ display: 'flex', alignItems: 'center', gap: 0.75 }}>
            <BulbIcon style={{ fontSize: 14, color: palette.primary.main }} aria-hidden /> {t('recruit.label.aiQuestions')}
          </Text>
          <Text variant="caption" color="text.secondary" component="div" sx={{ mb: 1 }}>{t('recruit.label.aiQuestionsHint')}</Text>
          <Box component="ol" sx={{ m: 0, pl: 2.5, fontSize: 13, lineHeight: 1.5 }}>
            {questions.map((q, i) => <li key={i}>{q}</li>)}
          </Box>
        </Box>
      )}
    </>
  )
}
