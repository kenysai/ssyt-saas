import { Alert, Box, Button, Chip, Paper, Typography } from '@mui/material'
import { AutoAwesome as ParseIcon } from '@mui/icons-material'
import { useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { candidateApi, type CandidateDetail } from '../api'
import { readEducation, readProjects, readWork } from '../analysis'
import { useIntakeStream } from '../useIntakeStream'
import { formatDateTime } from '../utils'
import { StreamProgress } from './StreamProgress'

function Section({ title, meta, children }: { title: string; meta?: string; children: React.ReactNode }) {
  return (
    <Paper variant="outlined" sx={{ p: 2 }}>
      <Box sx={{ display: 'flex', alignItems: 'baseline', gap: 1, mb: 1.5, pb: 1, borderBottom: 1, borderColor: 'divider' }}>
        <Typography variant="subtitle2">{title}</Typography>
        {meta && <Typography variant="caption" color="text.secondary">{meta}</Typography>}
      </Box>
      {children}
    </Paper>
  )
}

const Empty = ({ text }: { text: string }) => <Typography variant="body2" color="text.secondary" align="center" sx={{ py: 1 }}>{text}</Typography>

interface ResumeDetailPanelProps {
  candidate: CandidateDetail
  canEdit: boolean
  onChanged: () => void
}

// The resume of one candidate as the AI read it: education, work and projects, with the original text below. The
// banner starts (or repeats) the structure parse; a parse that fails leaves what is shown as it was.
export function ResumeDetailPanel({ candidate, canEdit, onChanged }: ResumeDetailPanelProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const { state, run } = useIntakeStream()
  const education = readEducation(candidate.education)
  const work = readWork(candidate.work_experience)
  const projects = readProjects(candidate.project_experience)
  const noStructure = work.length === 0 && projects.length === 0
  const analyzing = candidate.analysis_status === 'analyzing'

  const parse = async () => {
    const end = await run((onEvent, signal) => candidateApi.parseStructureStream(candidate.id, onEvent, signal))
    if (end.failed) toast.error(t('recruit.intake.resume.parseFailed'))
    else toast.success(t('recruit.intake.resume.parseDone'))
    onChanged()
    queryClient.invalidateQueries({ queryKey: ['candidates'] })
  }

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
      <Alert
        severity="info"
        action={canEdit && !analyzing && (
          <Button color="inherit" size="small" startIcon={<ParseIcon />} onClick={parse} disabled={state.busy || !candidate.resume_text}>
            {t(noStructure ? 'recruit.intake.resume.parseNow' : 'recruit.intake.resume.reparse')}
          </Button>
        )}
      >
        {analyzing ? t('recruit.intake.resume.analyzing') : noStructure ? t('recruit.intake.resume.noStructure') : t('recruit.intake.resume.structured')}
      </Alert>
      <StreamProgress kind="parse" state={state} expectedChars={2500} />

      <Section title={t('recruit.intake.resume.education')}>
        {education.length === 0 ? <Empty text={t('recruit.intake.resume.noEducation')} /> : education.map((e, i) => (
          <Box key={i} sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap', py: 0.25 }}>
            <Typography variant="caption" color="text.secondary" sx={{ width: 140, fontFamily: 'monospace' }}>{e.period || '-'}</Typography>
            <Typography variant="body2" sx={{ fontWeight: 600 }}>{e.school || '-'}</Typography>
            {[e.degree, e.major].filter(Boolean).map((x) => <Typography key={x} variant="body2" color="text.secondary">· {x}</Typography>)}
            {e.type.includes('非全日制') && <Chip size="small" color="warning" variant="outlined" label={t('recruit.intake.resume.partTime')} />}
          </Box>
        ))}
      </Section>

      <Section title={t('recruit.intake.resume.work')} meta={work.length > 0 ? t('recruit.intake.resume.workCount', { count: work.length }) : undefined}>
        {work.length === 0 ? <Empty text={t('recruit.intake.resume.noWork')} /> : work.map((w, i) => (
          <Box key={i} sx={{ pl: 2.5, pb: 2, position: 'relative', borderLeft: i < work.length - 1 ? 1 : 0, borderColor: 'divider', ml: 0.75, '&::before': { content: '""', position: 'absolute', left: -5, top: 6, width: 9, height: 9, borderRadius: '50%', bgcolor: 'primary.main' } }}>
            <Typography variant="caption" color="text.secondary" sx={{ fontFamily: 'monospace' }}>{w.period || '-'}</Typography>
            <Typography variant="body2" sx={{ fontWeight: 600 }}>{w.company || '-'}{w.title && <Typography component="span" variant="body2" color="text.secondary"> · {w.title}</Typography>}</Typography>
            {w.duties && <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap', mt: 0.5 }}>{w.duties}</Typography>}
          </Box>
        ))}
      </Section>

      <Section title={t('recruit.intake.resume.projects')} meta={projects.length > 0 ? t('recruit.intake.resume.projectCount', { count: projects.length }) : undefined}>
        {projects.length === 0 ? <Empty text={t('recruit.intake.resume.noProjects')} /> : (
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
            {projects.map((p, i) => (
              <Paper key={i} variant="outlined" sx={{ p: 1.5 }}>
                <Box sx={{ display: 'flex', justifyContent: 'space-between', gap: 1 }}>
                  <Typography variant="body2" sx={{ fontWeight: 600 }}>{p.name || t('recruit.intake.resume.projectN', { n: i + 1 })}</Typography>
                  {p.period && <Typography variant="caption" color="text.secondary" sx={{ fontFamily: 'monospace' }}>{p.period}</Typography>}
                </Box>
                {p.description && <Typography variant="body2" sx={{ mt: 0.5 }}><Typography component="span" variant="body2" color="text.secondary">{t('recruit.intake.resume.description')}</Typography>{p.description}</Typography>}
                {p.responsibilities && <Typography variant="body2" sx={{ mt: 0.5, whiteSpace: 'pre-wrap' }}><Typography component="span" variant="body2" color="text.secondary">{t('recruit.intake.resume.responsibilities')}</Typography>{p.responsibilities}</Typography>}
                {p.tech_stack.length > 0 && <Box sx={{ display: 'flex', gap: 0.5, flexWrap: 'wrap', mt: 1 }}>{p.tech_stack.map((s, k) => <Chip key={k} size="small" label={s} />)}</Box>}
              </Paper>
            ))}
          </Box>
        )}
      </Section>

      <Section title={t('recruit.intake.resume.original')}>
        {candidate.resume_text ? (
          <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap', wordBreak: 'break-word', maxHeight: 480, overflow: 'auto' }}>{candidate.resume_text}</Typography>
        ) : (
          <Alert severity="info">{t('recruit.message.noResume')}</Alert>
        )}
        <Typography variant="caption" color="text.secondary" component="div" sx={{ mt: 2 }}>
          {t('recruit.label.enteredBy', { name: candidate.created_by_name || t('recruit.label.system'), time: formatDateTime(candidate.created_at) })}
        </Typography>
      </Section>
    </Box>
  )
}
