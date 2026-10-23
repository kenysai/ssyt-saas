import { useMemo, useState } from 'react'
import {
  Alert, Box, Button, Checkbox, Chip, CircularProgress, Dialog, DialogActions, DialogContent, DialogTitle, FormControl, IconButton, InputAdornment, InputLabel, LinearProgress,
  MenuItem, Select, Table, TableBody, TableCell, TableHead, TableRow, TextField, Typography,
} from '@mui/material'
import { Close as CloseIcon, Search as SearchIcon } from '@mui/icons-material'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { candidateApi, type Job, type PoolCandidate } from '../api'
import { degreeOf, matchTier, passesSalary, passesYears, ruleMatcher, type MatchTier, type PoolMatchResult, type PoolMatcher, type SalaryFilter, type YearsFilter } from '../poolMatch'
import { POOL_ACTIVATE_BATCH_LIMIT, classifyActivation, degreeLabel, fetchAllPool, type ActivationOutcome } from '../poolUtils'
import { directionLabel, errorMessage, formatSalaryRange, reasonLabel } from '../utils'

interface FindFromPoolDialogProps {
  job: Job
  onClose: () => void
  // How a person is scored against the vacancy; the rules of rims unless another matcher is given.
  matcher?: PoolMatcher
}

type Stage = 'list' | 'confirm' | 'submitting' | 'results'

interface Row {
  c: PoolCandidate
  match: PoolMatchResult
}

interface Result {
  c: PoolCandidate
  outcome: ActivationOutcome
  detail: string
}

const EMPTY_FILTERS = { keyword: '', direction: '', city: '', years: '' as YearsFilter, degree: '', salary: '' as SalaryFilter }

const TIER_COLOR: Record<MatchTier, 'success' | 'warning' | 'default'> = { strong: 'success', ok: 'warning', low: 'default', none: 'default' }
const OUTCOMES: ActivationOutcome[] = ['success', 'already', 'outOfScope', 'closed', 'failed']
const OUTCOME_COLOR: Record<ActivationOutcome, 'success' | 'info' | 'warning' | 'error'> = { success: 'success', already: 'info', outOfScope: 'warning', closed: 'warning', failed: 'error' }

const unique = (values: (string | null | undefined)[]) => [...new Set(values.filter((v): v is string => !!v))]
const isCity = (city: string | null | undefined) => !!city && city !== '未知'

// From a vacancy that is hiring: the people of the talent pool the viewer may see, scored against the vacancy by rules,
// and the means to take up to twenty of them to it at once. The activations go one after the other, each is its own
// request with its own answer (a person somebody else took first does not stop the rest), and the result tells each.
export function FindFromPoolDialog({ job, onClose, matcher = ruleMatcher }: FindFromPoolDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [stage, setStage] = useState<Stage>('list')
  const [filters, setFilters] = useState(EMPTY_FILTERS)
  const [selected, setSelected] = useState<Set<number>>(new Set())
  const [results, setResults] = useState<Result[]>([])
  const [progress, setProgress] = useState({ done: 0, total: 0 })

  const { data, isLoading, isError, refetch, isFetching } = useQuery({
    queryKey: ['candidates', 'pool-all', job.id],
    queryFn: fetchAllPool,
    refetchOnWindowFocus: false,
  })
  const candidates = useMemo(() => data?.items ?? [], [data])

  const rows: Row[] = useMemo(() => candidates.map((c) => ({ c, match: matcher.match(c, job) })), [candidates, matcher, job])
  const directions = useMemo(() => unique(rows.map((r) => r.c.reserve_direction)), [rows])
  const cities = useMemo(() => unique(rows.map((r) => r.c.base_city).filter(isCity)), [rows])
  const degrees = useMemo(() => unique(rows.map((r) => degreeOf(r.c.education))), [rows])

  const shown = useMemo(() => {
    const kw = filters.keyword.trim().toLowerCase()
    return rows
      .filter(({ c }) => {
        const searchable = [c.name, c.reserve_direction, c.reserve_reason, c.base_city, degreeOf(c.education), c.created_by_name, ...(c.reserve_tags ?? [])]
          .filter(Boolean).join(' ').toLowerCase()
        return (!kw || searchable.includes(kw))
          && (!filters.direction || c.reserve_direction === filters.direction)
          && (!filters.city || c.base_city === filters.city)
          && passesYears(c.years_of_experience, filters.years)
          && (!filters.degree || degreeOf(c.education) === filters.degree)
          && passesSalary(c.expected_salary, filters.salary)
      })
      .sort((a, b) => (b.match.score ?? -1) - (a.match.score ?? -1))
  }, [rows, filters])

  const chosen = rows.filter((r) => selected.has(r.c.id))
  const hasFilters = Object.values(filters).some(Boolean)
  const submitting = stage === 'submitting'
  const update = (patch: Partial<typeof filters>) => setFilters((f) => ({ ...f, ...patch }))

  const toggle = (id: number) => {
    if (selected.has(id)) {
      const next = new Set(selected)
      next.delete(id)
      return setSelected(next)
    }
    if (selected.size >= POOL_ACTIVATE_BATCH_LIMIT) return toast.warning(t('recruit.pool.find.limitReached', { max: POOL_ACTIVATE_BATCH_LIMIT }))
    setSelected(new Set(selected).add(id))
  }

  const selectShown = () => {
    const next = new Set(selected)
    for (const r of shown) if (next.size < POOL_ACTIVATE_BATCH_LIMIT) next.add(r.c.id)
    if (shown.some((r) => !next.has(r.c.id))) toast.warning(t('recruit.pool.find.limitSelectedFirst', { count: shown.length, max: POOL_ACTIVATE_BATCH_LIMIT }))
    setSelected(next)
  }

  const submit = async () => {
    const people = chosen.map((r) => r.c)
    setStage('submitting')
    setProgress({ done: 0, total: people.length })
    const out: Result[] = []
    for (const c of people) {
      try {
        await candidateApi.recommend(c.id, { job_id: job.id })
        out.push({ c, outcome: 'success', detail: t('recruit.pool.find.result.successDetail', { job: job.title }) })
      } catch (err) {
        const outcome = classifyActivation(err)
        out.push({ c, outcome, detail: errorMessage(t, err, t('recruit.pool.find.result.failedDetail')) })
      }
      setProgress({ done: out.length, total: people.length })
    }
    setResults(out)
    setStage('results')
    if (out.some((r) => r.outcome === 'success')) {
      for (const key of ['candidates', 'jobs', 'project-teams', 'candidate-timeline']) queryClient.invalidateQueries({ queryKey: [key] })
    }
  }

  const continueSelecting = () => {
    setStage('list')
    setSelected(new Set())
    setResults([])
    setFilters(EMPTY_FILTERS)
    void refetch()
  }

  const close = () => {
    if (submitting) return toast.info(t('recruit.pool.find.cannotClose'))
    onClose()
  }

  const separator = t('recruit.pool.find.separator')
  const subtitle = [job.project_team_name, job.base_location, formatSalaryRange(job.salary_min, job.salary_max) || t('recruit.pool.find.salaryTbd'), t('recruit.pool.find.headcount', { count: job.headcount })]
    .filter(Boolean).join(' · ')
  const counts = OUTCOMES.map((o) => ({ outcome: o, count: results.filter((r) => r.outcome === o).length }))

  const pending = <Typography component="span" variant="body2" color="warning.main" sx={{ fontWeight: 600 }}>{t('recruit.pool.find.pending')}</Typography>

  return (
    <Dialog open onClose={close} maxWidth="xl" fullWidth slotProps={{ paper: { sx: { height: 'min(900px, 92vh)' } } }}>
      <DialogTitle sx={{ display: 'flex', alignItems: 'flex-start', justifyContent: 'space-between', gap: 2 }}>
        <Box>
          {stage === 'results' ? t('recruit.pool.find.resultTitle') : t('recruit.pool.find.title', { job: job.title })}
          <Typography variant="caption" color="text.secondary" component="div">{subtitle}</Typography>
        </Box>
        <IconButton size="small" aria-label={t('common.action.close')} disabled={submitting} onClick={close}><CloseIcon /></IconButton>
      </DialogTitle>

      <DialogContent dividers sx={{ display: 'flex', flexDirection: 'column', gap: 1.5, minHeight: 0 }}>
        {stage === 'list' && (
          <>
            <Alert severity="info" sx={{ flexShrink: 0 }}>
              <Box sx={{ display: 'flex', justifyContent: 'space-between', gap: 2, flexWrap: 'wrap' }}>
                <Box>
                  <div>{t('recruit.pool.find.scopeNote', { count: data?.total ?? 0 })}</div>
                  <div>{t('recruit.pool.find.ruleNote')}</div>
                </Box>
                <Box sx={{ display: 'flex', gap: 0.75, alignItems: 'center', flexWrap: 'wrap' }}>
                  <Chip size="small" color="success" label={t('recruit.pool.find.legendStrong')} />
                  <Chip size="small" color="warning" label={t('recruit.pool.find.legendOk')} />
                  <Chip size="small" label={t('recruit.pool.find.legendLow')} />
                </Box>
              </Box>
            </Alert>

            <Box sx={{ display: 'flex', gap: 1.5, flexWrap: 'wrap', alignItems: 'center', flexShrink: 0 }}>
              <TextField
                size="small"
                sx={{ minWidth: 260 }}
                placeholder={t('recruit.pool.find.filter.keyword')}
                value={filters.keyword}
                onChange={(e) => update({ keyword: e.target.value })}
                slotProps={{ input: { startAdornment: <InputAdornment position="start"><SearchIcon fontSize="small" /></InputAdornment> } }}
              />
              <FormControl size="small" sx={{ minWidth: 120 }}>
                <InputLabel id="find-pool-direction-label">{t('recruit.field.direction')}</InputLabel>
                <Select labelId="find-pool-direction-label" value={filters.direction} label={t('recruit.field.direction')} onChange={(e) => update({ direction: e.target.value })}>
                  <MenuItem value="">{t('recruit.pool.filter.allDirections')}</MenuItem>
                  {directions.map((d) => <MenuItem key={d} value={d}>{directionLabel(t, d)}</MenuItem>)}
                </Select>
              </FormControl>
              <FormControl size="small" sx={{ minWidth: 120 }}>
                <InputLabel id="find-pool-city-label">{t('recruit.pool.find.filter.city')}</InputLabel>
                <Select labelId="find-pool-city-label" value={filters.city} label={t('recruit.pool.find.filter.city')} onChange={(e) => update({ city: e.target.value })}>
                  <MenuItem value="">{t('recruit.pool.find.filter.allCities')}</MenuItem>
                  {cities.map((c) => <MenuItem key={c} value={c}>{c}</MenuItem>)}
                </Select>
              </FormControl>
              <FormControl size="small" sx={{ minWidth: 130 }}>
                <InputLabel id="find-pool-years-label">{t('recruit.pool.find.filter.years')}</InputLabel>
                <Select labelId="find-pool-years-label" value={filters.years} label={t('recruit.pool.find.filter.years')} onChange={(e) => update({ years: e.target.value as YearsFilter })}>
                  <MenuItem value="">{t('recruit.pool.find.filter.anyYears')}</MenuItem>
                  <MenuItem value="0-3">{t('recruit.pool.find.filter.years03')}</MenuItem>
                  <MenuItem value="3-5">{t('recruit.pool.find.filter.years35')}</MenuItem>
                  <MenuItem value="5-8">{t('recruit.pool.find.filter.years58')}</MenuItem>
                  <MenuItem value="8+">{t('recruit.pool.find.filter.years8')}</MenuItem>
                </Select>
              </FormControl>
              <FormControl size="small" sx={{ minWidth: 120 }}>
                <InputLabel id="find-pool-degree-label">{t('recruit.pool.filter.degree')}</InputLabel>
                <Select labelId="find-pool-degree-label" value={filters.degree} label={t('recruit.pool.filter.degree')} onChange={(e) => update({ degree: e.target.value })}>
                  <MenuItem value="">{t('recruit.pool.filter.anyDegree')}</MenuItem>
                  {degrees.map((d) => <MenuItem key={d} value={d}>{degreeLabel(t, d)}</MenuItem>)}
                </Select>
              </FormControl>
              <FormControl size="small" sx={{ minWidth: 130 }}>
                <InputLabel id="find-pool-salary-label">{t('recruit.column.expectedSalary')}</InputLabel>
                <Select labelId="find-pool-salary-label" value={filters.salary} label={t('recruit.column.expectedSalary')} onChange={(e) => update({ salary: e.target.value as SalaryFilter })}>
                  <MenuItem value="">{t('recruit.pool.find.filter.anySalary')}</MenuItem>
                  <MenuItem value="0-20">{t('recruit.pool.find.filter.salary020')}</MenuItem>
                  <MenuItem value="20-30">{t('recruit.pool.find.filter.salary2030')}</MenuItem>
                  <MenuItem value="30-40">{t('recruit.pool.find.filter.salary3040')}</MenuItem>
                  <MenuItem value="40+">{t('recruit.pool.find.filter.salary40')}</MenuItem>
                </Select>
              </FormControl>
              <Button size="small" disabled={!hasFilters} onClick={() => setFilters(EMPTY_FILTERS)}>{t('recruit.pool.find.filter.clear')}</Button>
            </Box>

            <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexShrink: 0 }}>
              <Typography variant="body2" color="text.secondary">{t('recruit.pool.find.matched', { count: shown.length })}</Typography>
              <Button size="small" disabled={shown.length === 0} onClick={selectShown}>{t('recruit.pool.find.selectShown')}</Button>
            </Box>

            <Box sx={{ flex: 1, minHeight: 200, overflow: 'auto', border: 1, borderColor: 'divider', borderRadius: 1 }}>
              {isLoading ? (
                <Box sx={{ p: 4, display: 'flex', justifyContent: 'center' }} role="status" aria-label={t('common.message.loading')}><CircularProgress /></Box>
              ) : isError ? (
                <Alert severity="error" action={<Button color="inherit" size="small" disabled={isFetching} onClick={() => void refetch()}>{t('recruit.action.retry')}</Button>}>
                  {t('recruit.pool.find.loadFailed')}
                </Alert>
              ) : shown.length === 0 ? (
                <Box sx={{ p: 4, textAlign: 'center' }}>
                  <Typography sx={{ fontWeight: 600 }}>{t('recruit.pool.find.emptyTitle')}</Typography>
                  <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>{t(hasFilters ? 'recruit.pool.find.emptyFiltered' : 'recruit.pool.find.emptyAll')}</Typography>
                  {hasFilters && <Button size="small" sx={{ mt: 1 }} onClick={() => setFilters(EMPTY_FILTERS)}>{t('recruit.pool.find.filter.clear')}</Button>}
                </Box>
              ) : (
                <Table size="small" stickyHeader>
                  <TableHead>
                    <TableRow>
                      <TableCell padding="checkbox" />
                      <TableCell>{t('recruit.pool.find.column.candidate')}</TableCell>
                      <TableCell>{t('recruit.pool.column.owner')}</TableCell>
                      <TableCell>{t('recruit.pool.find.filter.city')}</TableCell>
                      <TableCell>{t('recruit.pool.column.yearsDegree')}</TableCell>
                      <TableCell>{t('recruit.column.expectedSalary')}</TableCell>
                      <TableCell>{t('recruit.pool.find.column.skills')}</TableCell>
                      <TableCell>{t('recruit.pool.find.column.match')}</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {shown.map(({ c, match }) => {
                      const tier = matchTier(match.score)
                      const degree = degreeOf(c.education)
                      const tags = c.reserve_tags ?? []
                      return (
                        <TableRow key={c.id} hover selected={selected.has(c.id)} onClick={() => toggle(c.id)} sx={{ cursor: 'pointer' }}>
                          <TableCell padding="checkbox" onClick={(e) => e.stopPropagation()}>
                            <Checkbox checked={selected.has(c.id)} onChange={() => toggle(c.id)} slotProps={{ input: { 'aria-label': t('recruit.pool.find.select', { name: c.name }) } }} />
                          </TableCell>
                          <TableCell>
                            <Typography variant="body2" sx={{ fontWeight: 600 }}>{c.name}</Typography>
                            <Typography variant="caption" color="text.secondary">
                              {c.reserve_direction ? directionLabel(t, c.reserve_direction) : pending} · {c.reserve_reason ? reasonLabel(t, c.reserve_reason) : t('recruit.label.pool')}
                            </Typography>
                          </TableCell>
                          <TableCell>{c.created_by_name || '—'}</TableCell>
                          <TableCell>{isCity(c.base_city) ? c.base_city : pending}</TableCell>
                          <TableCell>
                            <div>{c.years_of_experience != null && c.years_of_experience > 0 ? t('recruit.label.yearsOfExperience', { count: c.years_of_experience }) : pending}</div>
                            <Typography variant="caption" color="text.secondary">{degree ? degreeLabel(t, degree) : pending}</Typography>
                          </TableCell>
                          <TableCell>{c.expected_salary || pending}</TableCell>
                          <TableCell>
                            {tags.length > 0 ? (
                              <Box sx={{ display: 'flex', gap: 0.5, flexWrap: 'wrap', maxWidth: 220 }}>
                                {tags.slice(0, 5).map((tag) => <Chip key={tag} size="small" variant="outlined" label={tag} />)}
                              </Box>
                            ) : pending}
                          </TableCell>
                          <TableCell>
                            <Box sx={{ display: 'flex', alignItems: 'baseline', gap: 0.75 }}>
                              <Typography variant="subtitle2" color={TIER_COLOR[tier] === 'default' ? 'text.secondary' : `${TIER_COLOR[tier]}.main`}>{match.score ?? '—'}</Typography>
                              <Typography variant="caption" color="text.secondary">{t(`recruit.pool.find.tier.${tier}`)}</Typography>
                            </Box>
                            {match.missing.length > 0 && (
                              <Typography variant="caption" color="warning.main" component="div">
                                {t('recruit.pool.find.missingNote', { fields: match.missing.map((f) => t(`recruit.pool.find.missing.${f}`)).join(separator) })}
                              </Typography>
                            )}
                          </TableCell>
                        </TableRow>
                      )
                    })}
                  </TableBody>
                </Table>
              )}
            </Box>
          </>
        )}

        {stage === 'confirm' && (
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, maxWidth: 860, mx: 'auto', width: '100%' }}>
            <Alert severity="info">
              <Typography sx={{ fontWeight: 600 }}>{t('recruit.pool.find.confirmTitle', { count: chosen.length, job: job.title })}</Typography>
              <Typography variant="body2">{t('recruit.pool.find.confirmHint', { team: job.project_team_name || '—' })}</Typography>
            </Alert>
            <Box sx={{ display: 'flex', gap: 1, flexWrap: 'wrap' }}>
              {chosen.map(({ c, match }) => (
                <Chip key={c.id} variant="outlined" label={t('recruit.pool.find.chosenChip', { name: c.name, score: match.score ?? t('recruit.pool.find.tier.none') })} />
              ))}
            </Box>
            <Alert severity="warning">{t('recruit.pool.find.confirmScopeNote')}</Alert>
          </Box>
        )}

        {stage === 'submitting' && (
          <Box sx={{ m: 'auto', textAlign: 'center', width: 'min(420px, 80%)' }} role="status" aria-live="polite">
            <CircularProgress />
            <Typography variant="h6" sx={{ mt: 2 }}>{t('recruit.pool.find.submitting')}</Typography>
            <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>{t('recruit.pool.find.progress', { done: progress.done, total: progress.total })}</Typography>
            <LinearProgress variant="determinate" value={progress.total ? Math.round((progress.done / progress.total) * 100) : 0} />
            <Typography variant="caption" color="text.secondary" sx={{ mt: 1.5, display: 'block' }}>{t('recruit.pool.find.cannotClose')}</Typography>
          </Box>
        )}

        {stage === 'results' && (
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, maxWidth: 960, mx: 'auto', width: '100%' }}>
            <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(5, 1fr)', gap: 1 }} aria-label={t('recruit.pool.find.resultSummary')}>
              {counts.map(({ outcome, count }) => (
                <Box key={outcome} sx={{ p: 1.5, textAlign: 'center', bgcolor: 'action.hover', borderRadius: 1 }}>
                  <Typography variant="h6" color={`${OUTCOME_COLOR[outcome]}.main`}>{count}</Typography>
                  <Typography variant="caption" color="text.secondary">{t(`recruit.pool.find.result.${outcome}`)}</Typography>
                </Box>
              ))}
            </Box>
            <Box sx={{ border: 1, borderColor: 'divider', borderRadius: 1 }}>
              {results.map(({ c, outcome, detail }) => (
                <Box key={c.id} data-testid="activation-result" sx={{ display: 'grid', gridTemplateColumns: '190px 120px 1fr', gap: 1.5, alignItems: 'center', px: 1.5, py: 1, borderBottom: 1, borderColor: 'divider', '&:last-child': { borderBottom: 0 } }}>
                  <Box>
                    <Typography variant="body2" sx={{ fontWeight: 600 }}>{c.name}</Typography>
                    <Typography variant="caption" color="text.secondary">{c.reserve_direction ? directionLabel(t, c.reserve_direction) : t('recruit.pool.find.directionPending')}</Typography>
                  </Box>
                  <Chip size="small" color={OUTCOME_COLOR[outcome]} label={t(`recruit.pool.find.result.${outcome}`)} sx={{ justifySelf: 'start' }} />
                  <Typography variant="body2" color="text.secondary">{detail}</Typography>
                </Box>
              ))}
            </Box>
          </Box>
        )}
      </DialogContent>

      <DialogActions sx={{ justifyContent: 'space-between' }}>
        {stage === 'list' && (
          <>
            <Typography variant="body2" color="text.secondary">{t('recruit.pool.find.selectedSummary', { count: selected.size, max: POOL_ACTIVATE_BATCH_LIMIT })}</Typography>
            <Box sx={{ display: 'flex', gap: 1 }}>
              <Button onClick={close}>{t('common.action.cancel')}</Button>
              <Button variant="contained" disabled={selected.size === 0} onClick={() => setStage('confirm')}>{t('recruit.pool.find.next')}</Button>
            </Box>
          </>
        )}
        {stage === 'confirm' && (
          <>
            <Typography variant="body2" color="text.secondary">{t('recruit.pool.find.confirmCount', { count: chosen.length })}</Typography>
            <Box sx={{ display: 'flex', gap: 1 }}>
              <Button onClick={() => setStage('list')}>{t('recruit.pool.find.back')}</Button>
              <Button variant="contained" onClick={() => void submit()}>{t('recruit.pool.find.submit')}</Button>
            </Box>
          </>
        )}
        {stage === 'submitting' && (
          <>
            <Typography variant="body2" color="text.secondary">{t('recruit.pool.find.doNotRefresh')}</Typography>
            <Button disabled>{t('recruit.pool.find.submitting')}</Button>
          </>
        )}
        {stage === 'results' && (
          <>
            <Typography variant="body2" color="text.secondary">{t('recruit.pool.find.resultCount', { count: results.length })}</Typography>
            <Box sx={{ display: 'flex', gap: 1 }}>
              <Button onClick={continueSelecting}>{t('recruit.pool.find.continue')}</Button>
              <Button variant="contained" onClick={onClose}>{t('recruit.pool.find.done')}</Button>
            </Box>
          </>
        )}
      </DialogActions>
    </Dialog>
  )
}
