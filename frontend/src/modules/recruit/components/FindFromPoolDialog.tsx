import { useMemo, useState } from 'react'
import { Alert, Button, Checkbox, Input, Modal, Progress, Select, Spin, Table, Tag } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import { CloseIcon, SearchIcon } from '@/ui/icons'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast, cityLabel } from '@/components'
import { Box, Field, HiddenLabel, Loading, Text } from '@/ui'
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

// A row as antd takes it: keyed, so the table and its tests can follow a person across a re-read.
type PoolRow = Row & { key: number }

interface Result {
  c: PoolCandidate
  outcome: ActivationOutcome
  detail: string
}

const EMPTY_FILTERS = { keyword: '', direction: '', city: '', years: '' as YearsFilter, degree: '', salary: '' as SalaryFilter }

const TIER_COLOR: Record<MatchTier, 'success' | 'warning' | 'default'> = { strong: 'success', ok: 'warning', low: 'default', none: 'default' }
const OUTCOMES: ActivationOutcome[] = ['success', 'already', 'outOfScope', 'closed', 'failed']
const OUTCOME_COLOR: Record<ActivationOutcome, 'success' | 'info' | 'warning' | 'error'> = { success: 'success', already: 'info', outOfScope: 'warning', closed: 'warning', failed: 'error' }
// The tag of a result: the same tones, named the way antd names them.
const OUTCOME_TAG: Record<ActivationOutcome, 'success' | 'processing' | 'warning' | 'error'> = { success: 'success', already: 'processing', outOfScope: 'warning', closed: 'warning', failed: 'error' }
// The fill of a block, which the palette has no name for (MUI's `action.hover`).
const HOVER_FILL = 'rgba(0, 0, 0, 0.04)'
// A tag in a row of tags: the row's gap sets the spacing.
const TAG = { marginInlineEnd: 0 } as const

const unique = (values: (string | null | undefined)[]) => [...new Set(values.filter((v): v is string => !!v))]
const isCity = (city: string | null | undefined) => !!city && city !== '未知'
// The city a person of the pool is in, as a screen shows it: the name of the district they have (浙江 / 杭州, in
// English Zhejiang / Hangzhou), else the city that was typed. One reader for the filter, the search box and the column,
// so the three always agree.
const cityOf = (c: PoolCandidate) => cityLabel(c.district_name, c.district_name_en, c.base_city)
// antd's Checkbox takes no `aria-label`; the name of the box that picks a person is the hidden label of its id.
const pickId = (id: number) => `pool-find-pick-${id}`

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
  const cities = useMemo(() => unique(rows.map((r) => cityOf(r.c)).filter(isCity)), [rows])
  const degrees = useMemo(() => unique(rows.map((r) => degreeOf(r.c.education))), [rows])

  const shown = useMemo(() => {
    const kw = filters.keyword.trim().toLowerCase()
    return rows
      .filter(({ c }) => {
        const searchable = [c.name, c.reserve_direction, c.reserve_reason, cityOf(c), degreeOf(c.education), c.created_by_name, ...(c.reserve_tags ?? [])]
          .filter(Boolean).join(' ').toLowerCase()
        return (!kw || searchable.includes(kw))
          && (!filters.direction || c.reserve_direction === filters.direction)
          && (!filters.city || cityOf(c) === filters.city)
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
  const subtitle = [job.project_team_name, cityLabel(job.district_name, job.district_name_en, job.base_location), formatSalaryRange(job.salary_min, job.salary_max) || t('recruit.pool.find.salaryTbd'), t('recruit.pool.find.headcount', { count: job.headcount })]
    .filter(Boolean).join(' · ')
  const counts = OUTCOMES.map((o) => ({ outcome: o, count: results.filter((r) => r.outcome === o).length }))

  const pending = <Text component="span" variant="body2" color="warning.main" sx={{ fontWeight: 600 }}>{t('recruit.pool.find.pending')}</Text>

  // One column per fact the list used to draw by hand; the checkbox stays a plain column so each box keeps the
  // accessible name that says whom it picks.
  const columns: ColumnsType<PoolRow> = [
    {
      title: '',
      width: 48,
      render: (_, row) => (
        <Box onClick={(e) => e.stopPropagation()}>
          <HiddenLabel htmlFor={pickId(row.c.id)}>{t('recruit.pool.find.select', { name: row.c.name })}</HiddenLabel>
          <Checkbox id={pickId(row.c.id)} checked={selected.has(row.c.id)} onChange={() => toggle(row.c.id)} />
        </Box>
      ),
    },
    {
      title: t('recruit.pool.find.column.candidate'),
      render: (_, { c }) => (
        <>
          <Text variant="inherit" sx={{ display: 'block', fontWeight: 600 }}>{c.name}</Text>
          <Text variant="inherit" color="text.secondary" sx={{ display: 'block', fontSize: 12 }}>
            {c.reserve_direction ? directionLabel(t, c.reserve_direction) : pending} · {c.reserve_reason ? reasonLabel(t, c.reserve_reason) : t('recruit.label.pool')}
          </Text>
        </>
      ),
    },
    {
      title: t('recruit.pool.column.owner'),
      render: (_, { c }) => c.created_by_name || '—',
    },
    {
      title: t('recruit.pool.find.filter.city'),
      render: (_, { c }) => (isCity(cityOf(c)) ? cityOf(c) : pending),
    },
    {
      title: t('recruit.pool.column.yearsDegree'),
      render: (_, { c }) => {
        const degree = degreeOf(c.education)
        return (
          <>
            <div>{c.years_of_experience != null && c.years_of_experience > 0 ? t('recruit.label.yearsOfExperience', { count: c.years_of_experience }) : pending}</div>
            <Text variant="inherit" color="text.secondary" sx={{ fontSize: 12 }}>{degree ? degreeLabel(t, degree) : pending}</Text>
          </>
        )
      },
    },
    {
      title: t('recruit.column.expectedSalary'),
      render: (_, { c }) => c.expected_salary || pending,
    },
    {
      title: t('recruit.pool.find.column.skills'),
      render: (_, { c }) => {
        const tags = c.reserve_tags ?? []
        return tags.length > 0 ? (
          <Box sx={{ display: 'flex', gap: 0.5, flexWrap: 'wrap', maxWidth: 220 }}>
            {tags.slice(0, 5).map((tag) => <Tag key={tag} variant="outlined" style={TAG}>{tag}</Tag>)}
          </Box>
        ) : pending
      },
    },
    {
      title: t('recruit.pool.find.column.match'),
      render: (_, { match }) => {
        const tier = matchTier(match.score)
        return (
          <>
            <Box sx={{ display: 'flex', alignItems: 'baseline', gap: 0.75 }}>
              <Text
                variant="inherit"
                color={TIER_COLOR[tier] === 'default' ? 'text.secondary' : `${TIER_COLOR[tier]}.main`}
                sx={{ fontSize: 13, fontWeight: 600 }}
              >
                {match.score ?? '—'}
              </Text>
              <Text variant="inherit" color="text.secondary" sx={{ fontSize: 12 }}>{t(`recruit.pool.find.tier.${tier}`)}</Text>
            </Box>
            {match.missing.length > 0 && (
              <Text variant="inherit" color="warning.main" sx={{ display: 'block', fontSize: 12 }}>
                {t('recruit.pool.find.missingNote', { fields: match.missing.map((f) => t(`recruit.pool.find.missing.${f}`)).join(separator) })}
              </Text>
            )}
          </>
        )
      },
    },
  ]

  return (
    <Modal
      open
      width={1140}
      // the cross sits in the title, as it did: no second one in the corner
      closable={false}
      onCancel={close}
      title={
        <Box sx={{ display: 'flex', alignItems: 'flex-start', justifyContent: 'space-between', gap: 2 }}>
          <Box>
            {stage === 'results' ? t('recruit.pool.find.resultTitle') : t('recruit.pool.find.title', { job: job.title })}
            <Text variant="caption" color="text.secondary" component="div">{subtitle}</Text>
          </Box>
          <Button type="text" size="small" aria-label={t('common.action.close')} disabled={submitting} onClick={close} icon={<CloseIcon aria-hidden />} />
        </Box>
      }
      footer={
        <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 2 }}>
          {stage === 'list' && (
            <>
              <Text variant="body2" color="text.secondary">{t('recruit.pool.find.selectedSummary', { count: selected.size, max: POOL_ACTIVATE_BATCH_LIMIT })}</Text>
              <Box sx={{ display: 'flex', gap: 1 }}>
                <Button onClick={close}>{t('common.action.cancel')}</Button>
                <Button type="primary" disabled={selected.size === 0} onClick={() => setStage('confirm')}>{t('recruit.pool.find.next')}</Button>
              </Box>
            </>
          )}
          {stage === 'confirm' && (
            <>
              <Text variant="body2" color="text.secondary">{t('recruit.pool.find.confirmCount', { count: chosen.length })}</Text>
              <Box sx={{ display: 'flex', gap: 1 }}>
                <Button onClick={() => setStage('list')}>{t('recruit.pool.find.back')}</Button>
                <Button type="primary" onClick={() => void submit()}>{t('recruit.pool.find.submit')}</Button>
              </Box>
            </>
          )}
          {stage === 'submitting' && (
            <>
              <Text variant="body2" color="text.secondary">{t('recruit.pool.find.doNotRefresh')}</Text>
              <Button disabled>{t('recruit.pool.find.submitting')}</Button>
            </>
          )}
          {stage === 'results' && (
            <>
              <Text variant="body2" color="text.secondary">{t('recruit.pool.find.resultCount', { count: results.length })}</Text>
              <Box sx={{ display: 'flex', gap: 1 }}>
                <Button onClick={continueSelecting}>{t('recruit.pool.find.continue')}</Button>
                <Button type="primary" onClick={onClose}>{t('recruit.pool.find.done')}</Button>
              </Box>
            </>
          )}
        </Box>
      }
      // the panel is as tall as the screen allows, and the list inside it scrolls rather than the page behind it
      styles={{
        container: { height: 'min(900px, 92vh)', display: 'flex', flexDirection: 'column' },
        body: { flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column', gap: 12, overflow: 'hidden' },
        header: { flexShrink: 0 },
        footer: { flexShrink: 0 },
      }}
    >
      {stage === 'list' && (
        <>
          <Alert
            type="info"
            style={{ flexShrink: 0 }}
            title={
              <Box sx={{ display: 'flex', justifyContent: 'space-between', gap: 2, flexWrap: 'wrap' }}>
                <Box>
                  <div>{t('recruit.pool.find.scopeNote', { count: data?.total ?? 0 })}</div>
                  <div>{t('recruit.pool.find.ruleNote')}</div>
                </Box>
                <Box sx={{ display: 'flex', gap: 0.75, alignItems: 'center', flexWrap: 'wrap' }}>
                  <Tag color="success" style={TAG}>{t('recruit.pool.find.legendStrong')}</Tag>
                  <Tag color="warning" style={TAG}>{t('recruit.pool.find.legendOk')}</Tag>
                  <Tag style={TAG}>{t('recruit.pool.find.legendLow')}</Tag>
                </Box>
              </Box>
            }
          />

          <Box sx={{ display: 'flex', gap: 1.5, flexWrap: 'wrap', alignItems: 'flex-end', flexShrink: 0 }}>
            <Input
              style={{ minWidth: 260 }}
              placeholder={t('recruit.pool.find.filter.keyword')}
              value={filters.keyword}
              onChange={(e) => update({ keyword: e.target.value })}
              prefix={<SearchIcon aria-hidden />}
            />
            <Field label={t('recruit.field.direction')} sx={{ width: 120 }}>
              <Select
                value={filters.direction}
                onChange={(value: string) => update({ direction: value })}
                options={[
                  { value: '', label: t('recruit.pool.filter.allDirections') },
                  ...directions.map((d) => ({ value: d, label: directionLabel(t, d) })),
                ]}
              />
            </Field>
            <Field label={t('recruit.pool.find.filter.city')} sx={{ width: 120 }}>
              <Select
                value={filters.city}
                onChange={(value: string) => update({ city: value })}
                options={[
                  { value: '', label: t('recruit.pool.find.filter.allCities') },
                  ...cities.map((c) => ({ value: c, label: c })),
                ]}
              />
            </Field>
            <Field label={t('recruit.pool.find.filter.years')} sx={{ width: 130 }}>
              <Select
                value={filters.years}
                onChange={(value: YearsFilter) => update({ years: value })}
                options={[
                  { value: '', label: t('recruit.pool.find.filter.anyYears') },
                  { value: '0-3', label: t('recruit.pool.find.filter.years03') },
                  { value: '3-5', label: t('recruit.pool.find.filter.years35') },
                  { value: '5-8', label: t('recruit.pool.find.filter.years58') },
                  { value: '8+', label: t('recruit.pool.find.filter.years8') },
                ]}
              />
            </Field>
            <Field label={t('recruit.pool.filter.degree')} sx={{ width: 120 }}>
              <Select
                value={filters.degree}
                onChange={(value: string) => update({ degree: value })}
                options={[
                  { value: '', label: t('recruit.pool.filter.anyDegree') },
                  ...degrees.map((d) => ({ value: d, label: degreeLabel(t, d) })),
                ]}
              />
            </Field>
            <Field label={t('recruit.column.expectedSalary')} sx={{ width: 130 }}>
              <Select
                value={filters.salary}
                onChange={(value: SalaryFilter) => update({ salary: value })}
                options={[
                  { value: '', label: t('recruit.pool.find.filter.anySalary') },
                  { value: '0-20', label: t('recruit.pool.find.filter.salary020') },
                  { value: '20-30', label: t('recruit.pool.find.filter.salary2030') },
                  { value: '30-40', label: t('recruit.pool.find.filter.salary3040') },
                  { value: '40+', label: t('recruit.pool.find.filter.salary40') },
                ]}
              />
            </Field>
            <Button size="small" disabled={!hasFilters} onClick={() => setFilters(EMPTY_FILTERS)}>{t('recruit.pool.find.filter.clear')}</Button>
          </Box>

          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexShrink: 0 }}>
            <Text variant="body2" color="text.secondary">{t('recruit.pool.find.matched', { count: shown.length })}</Text>
            <Button size="small" disabled={shown.length === 0} onClick={selectShown}>{t('recruit.pool.find.selectShown')}</Button>
          </Box>

          <Box sx={{ flex: 1, minHeight: 200, overflow: 'auto', border: 1, borderColor: 'divider', borderRadius: 1 }}>
            {isLoading ? (
              <Loading sx={{ p: 4, justifyContent: 'center', display: 'flex' }} />
            ) : isError ? (
              <Alert
                type="error"
                title={t('recruit.pool.find.loadFailed')}
                action={<Button size="small" disabled={isFetching} onClick={() => void refetch()}>{t('recruit.action.retry')}</Button>}
              />
            ) : shown.length === 0 ? (
              <Box sx={{ p: 4, textAlign: 'center' }}>
                <Text sx={{ fontWeight: 600 }}>{t('recruit.pool.find.emptyTitle')}</Text>
                <Text variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>{t(hasFilters ? 'recruit.pool.find.emptyFiltered' : 'recruit.pool.find.emptyAll')}</Text>
                {hasFilters && <Button size="small" style={{ marginTop: 8 }} onClick={() => setFilters(EMPTY_FILTERS)}>{t('recruit.pool.find.filter.clear')}</Button>}
              </Box>
            ) : (
              <Table
                size="small"
                pagination={false}
                rowKey="key"
                dataSource={shown.map(({ c, match }) => ({ key: c.id, c, match }))}
                columns={columns}
                rowClassName={(row) => (selected.has(row.c.id) ? 'ant-table-row-selected' : '')}
                onRow={(row) => ({ onClick: () => toggle(row.c.id), style: { cursor: 'pointer' } })}
              />
            )}
          </Box>
        </>
      )}

      {stage === 'confirm' && (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, maxWidth: 860, mx: 'auto', width: '100%', overflow: 'auto' }}>
          <Alert
            type="info"
            title={
              <>
                <Text sx={{ fontWeight: 600 }}>{t('recruit.pool.find.confirmTitle', { count: chosen.length, job: job.title })}</Text>
                <Text variant="body2">{t('recruit.pool.find.confirmHint', { team: job.project_team_name || '—' })}</Text>
              </>
            }
          />
          <Box sx={{ display: 'flex', gap: 1, flexWrap: 'wrap' }}>
            {chosen.map(({ c, match }) => (
              <Tag key={c.id} variant="outlined" style={TAG}>
                {t('recruit.pool.find.chosenChip', { name: c.name, score: match.score ?? t('recruit.pool.find.tier.none') })}
              </Tag>
            ))}
          </Box>
          <Alert type="warning" title={t('recruit.pool.find.confirmScopeNote')} />
        </Box>
      )}

      {stage === 'submitting' && (
        <Box sx={{ m: 'auto', textAlign: 'center', width: 'min(420px, 80%)' }} role="status" aria-live="polite">
          <Spin />
          <Text variant="h6" sx={{ mt: 2 }}>{t('recruit.pool.find.submitting')}</Text>
          <Text variant="body2" color="text.secondary" sx={{ mb: 2 }}>{t('recruit.pool.find.progress', { done: progress.done, total: progress.total })}</Text>
          <Progress percent={progress.total ? Math.round((progress.done / progress.total) * 100) : 0} size="small" />
          <Text variant="caption" color="text.secondary" sx={{ mt: 1.5, display: 'block' }}>{t('recruit.pool.find.cannotClose')}</Text>
        </Box>
      )}

      {stage === 'results' && (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, maxWidth: 960, mx: 'auto', width: '100%', overflow: 'auto' }}>
          <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(5, 1fr)', gap: 1 }} aria-label={t('recruit.pool.find.resultSummary')}>
            {counts.map(({ outcome, count }) => (
              <Box key={outcome} sx={{ p: 1.5, textAlign: 'center', bgcolor: HOVER_FILL, borderRadius: 1 }}>
                <Text variant="h6" color={`${OUTCOME_COLOR[outcome]}.main`}>{count}</Text>
                <Text variant="caption" color="text.secondary">{t(`recruit.pool.find.result.${outcome}`)}</Text>
              </Box>
            ))}
          </Box>
          <Box sx={{ border: 1, borderColor: 'divider', borderRadius: 1 }}>
            {results.map(({ c, outcome, detail }) => (
              <Box key={c.id} data-testid="activation-result" sx={{ display: 'grid', gridTemplateColumns: '190px 120px 1fr', gap: 1.5, alignItems: 'center', px: 1.5, py: 1, borderBottom: 1, borderColor: 'divider', '&:last-child': { borderBottom: 0 } }}>
                <Box>
                  <Text variant="body2" sx={{ fontWeight: 600 }}>{c.name}</Text>
                  <Text variant="caption" color="text.secondary">{c.reserve_direction ? directionLabel(t, c.reserve_direction) : t('recruit.pool.find.directionPending')}</Text>
                </Box>
                <Tag color={OUTCOME_TAG[outcome]} style={{ ...TAG, justifySelf: 'start' }}>{t(`recruit.pool.find.result.${outcome}`)}</Tag>
                <Text variant="body2" color="text.secondary">{detail}</Text>
              </Box>
            ))}
          </Box>
        </Box>
      )}
    </Modal>
  )
}
