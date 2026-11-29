import { useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { Alert, AutoComplete, Badge, Button, Form, Input, Modal, Popover, Select, Tag, Tooltip } from 'antd'
import { AddIcon, DeleteIcon, FilterIcon, RefreshIcon, StarIcon, UploadIcon } from '@/ui/icons'
import type { ColumnDef, RowSelection, SortModel } from '@/components/table/types'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, CityField, CityName, DataTable, ListPageShell, SelectionBar, useToast, DEFAULT_PAGE_SIZE, EMPTY_CITY, CITY_OTHER, type CityValue } from '@/components'
import { FilterInput, FilterSelect } from '@/components/antd/FilterControls'
import { Box, Text } from '@/ui'
import palette from '@/theme/palette'
import { useAuthStore } from '@/store/authStore'
import { CANDIDATE_STATUSES, EXAM_RECOMMENDATIONS, OFFER_STATUSES, RESERVE_DIRECTIONS, RESERVE_REASONS, candidateApi, jobApi, teamApi, type CandidateListItem, type CandidateSort, type Job, type ProjectTeam } from '../api'
import { AIScoreHoverCard } from '../components/AIScoreHoverCard'
import { BatchImportDialog } from '../components/BatchImportDialog'
import { CandidateDetailDrawer } from '../components/CandidateDetailDrawer'
import { CandidateFormDialog } from '../components/CandidateFormDialog'
import { CandidateStatusChip } from '../components/CandidateStatusChip'
import { CreatorFilter } from '../components/CreatorFilter'
import { LoadErrorAlert } from '../components/LoadErrorAlert'
import { ResumeUploadDialog } from '../components/ResumeUploadDialog'
import { ToPoolDialog } from '../components/ToPoolDialog'
import { offerStatusLabel } from '../offerUtils'
import { directionLabel, errorMessage, formatDateTime, isBrokenResponse, listOf, pageOf, parseTags, reasonLabel, relativeTimeWithMonths, statusLabel, toApiPage } from '../utils'

// While a row of the page is being analysed the list is read again this often, so the score appears by itself.
export const LIST_POLL_MS = 4000

const EMPTY_FILTERS = { status: '', creatorIds: [] as string[], teamId: '', jobTitle: '', examRec: '', offerStatus: '', city: EMPTY_CITY }

interface BatchPoolValues {
  direction: string
  reason: string
  tags: string
  note: string
}

const EMPTY_BATCH_POOL: BatchPoolValues = { direction: '', reason: '', tags: '', note: '' }

// The person's name opens the record: a link-looking button, so that it is still found as a button by its name.
const CELL_LINK = { fontSize: 13, fontWeight: 600, height: 'auto', padding: 0, textAlign: 'left' } as const
const CLEAR_LINK = { alignSelf: 'flex-start', padding: 0, height: 'auto' } as const

// The sort the grid's own sort model asks for. Without a column sorted, newest first.
function sortFromModel(model: SortModel): CandidateSort {
  const s = model[0]
  if (!s) return 'created_desc'
  if (s.field === 'ai_match_score') return s.sort === 'asc' ? 'score_low' : 'score_high'
  if (s.field === 'exam_score') return s.sort === 'asc' ? 'exam_low' : 'exam_high'
  return s.sort === 'asc' ? 'created_asc' : 'created_desc'
}

// What the 省-市 control of the filter row sends: a district's code when one was picked (the server counts the cities
// under a province as well), the text of 其他（手填）when a city outside the dictionary was typed, nothing when the
// row is empty.
function cityFilterParams(value: CityValue) {
  if (value.code && value.code !== CITY_OTHER) return { district_code: value.code }
  const text = value.text.trim()
  return text ? { base_city: text } : {}
}

export function CandidateListPage() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const canEdit = useAuthStore((s) => s.hasPermission('recruit:edit'))

  // The dashboard links here with ?offer_status=已发出, to list the people whose offer waits for an answer
  const [searchParams] = useSearchParams()
  const [filters, setFilters] = useState(() => ({ ...EMPTY_FILTERS, offerStatus: OFFER_STATUSES.find((s) => s === searchParams.get('offer_status')) ?? '' }))
  const [keyword, setKeyword] = useState('') // what is typed
  const [appliedKeyword, setAppliedKeyword] = useState('') // what was applied (Enter or leaving the box)
  const [filterOpen, setFilterOpen] = useState(false)
  const [sortModel, setSortModel] = useState<SortModel>([])
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: DEFAULT_PAGE_SIZE })
  const [drawerId, setDrawerId] = useState<number | null>(null)
  const [dialog, setDialog] = useState<'upload' | 'manual' | 'batch' | null>(null)
  const [poolTarget, setPoolTarget] = useState<CandidateListItem | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<CandidateListItem | null>(null)
  const [selection, setSelection] = useState<RowSelection>({ type: 'include', ids: new Set() })
  const selectedIds = Array.from(selection.ids, Number)
  const clearSelection = () => setSelection({ type: 'include', ids: new Set() })
  const [batchDialog, setBatchDialog] = useState<'toPool' | 'delete' | null>(null)
  const [batchLoading, setBatchLoading] = useState(false)
  // What is written into the pool lives in the dialog's form: it holds the four values and hands over a filled form.
  const [batchPoolForm] = Form.useForm<BatchPoolValues>()

  const resetPage = () => {
    setPaginationModel((m) => ({ ...m, page: 0 }))
    clearSelection()
  }
  const updateFilters = (patch: Partial<typeof filters>) => {
    setFilters((f) => ({ ...f, ...patch }))
    resetPage()
  }
  const applyKeyword = () => {
    if (keyword.trim() === appliedKeyword) return
    setAppliedKeyword(keyword.trim())
    resetPage()
  }

  const params = {
    status: filters.status,
    keyword: appliedKeyword,
    creator_ids: filters.creatorIds.join(','),
    project_team_id: filters.teamId ? Number(filters.teamId) : undefined,
    job_title: filters.jobTitle,
    exam_rec: filters.examRec || undefined,
    offer_status: OFFER_STATUSES.find((s) => s === filters.offerStatus),
    ...cityFilterParams(filters.city),
    sort: sortFromModel(sortModel),
  }
  const { data, isLoading, isError } = useQuery({
    queryKey: ['candidates', params, paginationModel],
    queryFn: () => candidateApi.list({ ...params, page: toApiPage(paginationModel.page), page_size: paginationModel.pageSize }),
    placeholderData: keepPreviousData,
    refetchInterval: (q) => (pageOf<CandidateListItem>(q.state.data).items.some((r) => r.analysis_status === 'analyzing') ? LIST_POLL_MS : false),
  })
  const { items: rows, total } = pageOf<CandidateListItem>(data)
  const loadFailed = isError || isBrokenResponse(data, 'page')

  const { data: teamsRes } = useQuery({ queryKey: ['project-teams'], queryFn: teamApi.list })
  const { data: jobsRes } = useQuery({ queryKey: ['jobs', 'all'], queryFn: () => jobApi.list() })
  const teams = listOf<ProjectTeam>(teamsRes)
  // The vacancy titles to pick from, each with how many candidates stand under every vacancy of that title.
  const titleOptions = useMemo(() => {
    const counts = new Map<string, number>()
    for (const j of listOf<Job>(jobsRes)) counts.set(j.title, (counts.get(j.title) ?? 0) + j.candidate_count)
    return [...counts.entries()].map(([title, count]) => ({ title, count }))
  }, [jobsRes])

  const retry = () => { for (const key of ['candidates', 'jobs', 'project-teams']) queryClient.invalidateQueries({ queryKey: [key] }) }

  const handleBatchToPool = async (values: BatchPoolValues) => {
    setBatchLoading(true)
    try {
      const payload = {
        direction: values.direction,
        reason: values.reason,
        tags: parseTags(values.tags),
        note: values.note.trim(),
      }
      const results = await Promise.allSettled(selectedIds.map((id) => candidateApi.toPool(id, payload)))
      const done = results.filter((r) => r.status === 'fulfilled').length
      const failed = selectedIds.length - done
      for (const key of ['candidates', 'jobs', 'project-teams', 'candidate-timeline']) queryClient.invalidateQueries({ queryKey: [key] })
      setBatchDialog(null)
      clearSelection()
      if (failed > 0) {
        toast.warning(t('recruit.batch.partial', { done, total: selectedIds.length, failed }))
      } else {
        toast.success(t('recruit.batch.toPoolSuccess', { count: done }))
      }
    } finally {
      setBatchLoading(false)
    }
  }

  const handleBatchDelete = async () => {
    setBatchLoading(true)
    try {
      const results = await Promise.allSettled(selectedIds.map((id) => candidateApi.remove(id)))
      const done = results.filter((r) => r.status === 'fulfilled').length
      const failed = selectedIds.length - done
      for (const key of ['candidates', 'jobs', 'project-teams']) queryClient.invalidateQueries({ queryKey: [key] })
      setBatchDialog(null)
      clearSelection()
      if (failed > 0) {
        toast.warning(t('recruit.batch.partial', { done, total: selectedIds.length, failed }))
      } else {
        toast.success(t('recruit.batch.deleteSuccess', { count: done }))
      }
    } finally {
      setBatchLoading(false)
    }
  }

  const activeFilterCount = (filters.creatorIds.length ? 1 : 0) + (filters.teamId ? 1 : 0) + (filters.jobTitle ? 1 : 0) + (filters.examRec ? 1 : 0) + (filters.offerStatus ? 1 : 0) + (filters.city.code || filters.city.text.trim() ? 1 : 0)

  const remove = useMutation({
    mutationFn: (id: number) => candidateApi.remove(id),
    onSuccess: () => {
      for (const key of ['candidates', 'jobs', 'project-teams']) queryClient.invalidateQueries({ queryKey: [key] })
      setDeleteTarget(null)
      toast.success(t('recruit.toast.deleteSuccess'))
    },
    onError: (err) => {
      setDeleteTarget(null)
      toast.error(errorMessage(t, err, t('recruit.toast.deleteFailed')))
    },
  })

  const reanalyze = useMutation({
    mutationFn: (id: number) => candidateApi.reanalyze(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['candidates'] }),
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.intake.eval.reanalyzeFailed'))),
  })

  const columns: ColumnDef<CandidateListItem>[] = [
    {
      field: 'name',
      headerName: t('recruit.column.candidate'),
      width: 155,
      sortable: false,
      renderCell: ({ row }) => (
        <Box sx={{ minWidth: 0, lineHeight: 1.4 }}>
          <Button type="link" style={CELL_LINK} onClick={() => setDrawerId(row.id)}>{row.name}</Button>
          <Text variant="caption" color="text.secondary" component="div">{row.phone}</Text>
        </Box>
      ),
    },
    {
      field: 'job_title',
      headerName: t('recruit.column.jobAndTeam'),
      flex: 1,
      minWidth: 180,
      sortable: false,
      renderCell: ({ row }) =>
        row.job_title ? (
          <Box sx={{ minWidth: 0, lineHeight: 1.4 }}>
            <Text variant="body2" noWrap>{row.job_title}</Text>
            <Text variant="caption" color="text.secondary" noWrap component="div">{row.project_team_name}</Text>
          </Box>
        ) : (
          <Text variant="body2" color="text.secondary">{t('recruit.label.noJob')}</Text>
        ),
    },
    {
      field: 'base_city',
      headerName: t('recruit.column.base'),
      width: 110,
      sortable: false,
      // A district is shown by the name the server composes (浙江 / 杭州) in the language of the screen; a city typed
      // by hand by what was typed.
      renderCell: ({ row }) => <CityName name={row.district_name} nameEn={row.district_name_en} text={row.base_city} />,
    },
    { field: 'expected_salary', headerName: t('recruit.column.expectedSalary'), width: 110, sortable: false },
    {
      field: 'current_status',
      headerName: t('recruit.column.status'),
      width: 110,
      sortable: false,
      renderCell: ({ row }) => <CandidateStatusChip candidate={row} />,
    },
    {
      field: 'interview_count',
      headerName: t('recruit.column.interviewRounds'),
      width: 88,
      sortable: false,
      renderCell: ({ value }) => (value ? t('recruit.label.rounds', { count: value }) : '-'),
    },
    {
      field: 'ai_match_score',
      headerName: t('recruit.column.aiScore'),
      width: 110,
      renderCell: ({ row }) => (
        <AIScoreHoverCard candidate={row} onRetry={canEdit ? () => reanalyze.mutate(row.id) : undefined} retrying={reanalyze.isPending && reanalyze.variables === row.id} />
      ),
    },
    {
      field: 'exam_score',
      headerName: t('recruit.exam.column'),
      width: 120,
      renderCell: ({ row }) => {
        if (row.exam_score == null) return '-'
        const rec = row.exam_recommendation
        return (
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
            <Text variant="body2">{row.exam_score}</Text>
            {rec && <Tag variant="outlined" color={rec === '推荐进面' ? 'success' : rec === '谨慎' ? 'warning' : 'error'}>{t(`recruit.exam.recommendation.${rec}`, rec)}</Tag>}
          </Box>
        )
      },
    },
    {
      field: 'created_at',
      headerName: t('recruit.column.createdAt'),
      width: 148,
      renderCell: ({ row }) => (
        <Box sx={{ lineHeight: 1.4 }}>
          <Text variant="body2">{formatDateTime(row.created_at)}</Text>
          <Text variant="caption" color="text.secondary">{relativeTimeWithMonths(t, row.created_at)}</Text>
        </Box>
      ),
    },
    ...(canEdit ? [{
      field: 'actions',
      headerName: t('common.label.actions'),
      // Wide enough for the two icon buttons side by side: at 80 they wrapped onto a second line and the
      // row grew to 81px, taller than every other list in the app.
      width: 96,
      sortable: false,
      renderCell: ({ row }: { row: CandidateListItem }) => (
        <Box>
          <Tooltip title={t('recruit.action.toPool')}>
            <Button
              type="text" size="small" aria-label={`${t('recruit.action.toPool')} ${row.name}`}
              icon={<StarIcon aria-hidden style={{ color: palette.warning.main }} />} onClick={() => setPoolTarget(row)}
            />
          </Tooltip>
          <Tooltip title={t('common.action.delete')}>
            <Button
              type="text" size="small" danger aria-label={`${t('common.action.delete')} ${row.name}`}
              icon={<DeleteIcon aria-hidden />} onClick={() => setDeleteTarget(row)}
            />
          </Tooltip>
        </Box>
      ),
    } satisfies ColumnDef<CandidateListItem>] : []),
  ]

  return (
    <ListPageShell
      actions={
        <>
          <Tooltip title={t('common.action.refresh')}>
            <Button
              type="text" size="small" aria-label={t('common.action.refresh')}
              icon={<RefreshIcon aria-hidden />} onClick={() => queryClient.invalidateQueries({ queryKey: ['candidates'] })}
            />
          </Tooltip>
          {canEdit && (
            <Button icon={<UploadIcon aria-hidden />} onClick={() => setDialog('batch')}>
              {t('recruit.action.batchImport')}
            </Button>
          )}
          {canEdit && (
            <Button type="primary" icon={<AddIcon aria-hidden />} onClick={() => setDialog('upload')}>
              {t('recruit.action.createCandidate')}
            </Button>
          )}
        </>
      }
      filters={
        <>
          <FilterSelect
            label={t('recruit.filter.status')}
            value={filters.status}
            onChange={(value: string) => updateFilters({ status: value })}
            options={[
              { value: '', label: t('recruit.filter.allStatuses') },
              ...CANDIDATE_STATUSES.map((s) => ({ value: s, label: statusLabel(t, s) })),
            ]}
            // wide enough for its own name inside the box plus the longest value: at 120 the value was cut to 全部状…
            style={{ width: 150 }}
          />
          <FilterInput
            label={t('recruit.filter.searchKeyword')}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onBlur={applyKeyword}
            onKeyDown={(e) => e.key === 'Enter' && applyKeyword()}
            style={{ width: 200 }}
          />
          {/* 项目组 and 录入人 are on the board's row too: the two views of one set of candidates keep them in the same
              place, instead of one hiding them behind a 筛选 button. */}
          <FilterSelect
            label={t('recruit.filter.team')}
            value={filters.teamId}
            onChange={(value: string) => updateFilters({ teamId: value })}
            options={[
              { value: '', label: t('recruit.filter.allTeams') },
              ...teams.map((tm) => ({ value: String(tm.id), label: tm.name })),
            ]}
            style={{ width: 150 }}
          />
          <CreatorFilter value={filters.creatorIds} onChange={(ids) => updateFilters({ creatorIds: ids })} />
          <Badge dot={activeFilterCount > 0} color="blue">
            <Popover
              open={filterOpen}
              onOpenChange={setFilterOpen}
              trigger="click"
              placement="bottomLeft"
              content={
                <Box sx={{ width: 320, display: 'flex', flexDirection: 'column', gap: 2 }}>
                  {/* No name over these: a name over a box costs the panel a line each and reads as a form, while the
                      control carries its own name here as it does in the strip (FilterSelect). */}
                  <FilterSelect
                    label={t('recruit.filter.offerStatus')}
                    value={filters.offerStatus}
                    onChange={(value: string) => updateFilters({ offerStatus: value })}
                    options={[
                      { value: '', label: t('common.option.all') },
                      ...OFFER_STATUSES.map((s) => ({ value: s, label: offerStatusLabel(t, s) })),
                    ]}
                    style={{ width: '100%' }}
                  />
                  <FilterSelect
                    label={t('recruit.exam.filter')}
                    value={filters.examRec}
                    onChange={(value: string) => updateFilters({ examRec: value })}
                    options={[
                      { value: '', label: t('recruit.exam.filterAll') },
                      ...EXAM_RECOMMENDATIONS.map((r) => ({ value: r, label: t(`recruit.exam.recommendation.${r}`) })),
                      { value: 'none', label: t('recruit.exam.filterNone') },
                    ]}
                    style={{ width: '100%' }}
                  />
                  {/* Where somebody is based: a district of the 省-市 dictionary (a province takes in its cities), or a
                      city typed as 其他（手填）. The name is its placeholder: a cascader has no room for one. */}
                  <CityField
                    label={t('recruit.field.base_city')}
                    placeholder={t('recruit.field.base_city')}
                    value={filters.city}
                    onChange={(city) => updateFilters({ city })}
                  />
                  {/* A vacancy title is typed freely or picked from the titles in use, each with how many candidates it has. */}
                  <AutoComplete
                    placeholder={t('recruit.filter.jobTitle')}
                    aria-label={t('recruit.filter.jobTitle')}
                      value={filters.jobTitle}
                      options={titleOptions.map((o) => ({
                        value: o.title,
                        label: t('recruit.label.titleWithCount', { title: o.title, count: o.count }),
                      }))}
                      onChange={(value: string) => updateFilters({ jobTitle: value })}
                    style={{ width: '100%' }}
                  />
                  <Button type="link" style={CLEAR_LINK}
                    onClick={() => updateFilters({ creatorIds: [], teamId: '', jobTitle: '', examRec: '', offerStatus: '', city: EMPTY_CITY })}>
                    {t('recruit.action.clearFilters')}
                  </Button>
                </Box>
              }
            >
              <Button icon={<FilterIcon aria-hidden />} aria-expanded={filterOpen}>{t('recruit.action.filter')}</Button>
            </Popover>
          </Badge>
        </>
      }
      selectionBar={
        canEdit ? (
          <SelectionBar count={selectedIds.length} onClear={clearSelection}>
            <Button
              size="small"
              type="primary"
              icon={<StarIcon aria-hidden />}
              disabled={batchLoading}
              onClick={() => { batchPoolForm.resetFields(); setBatchDialog('toPool') }}
            >
              {t('recruit.action.batchToPool')}
            </Button>
            <Button
              size="small"
              danger
              icon={<DeleteIcon aria-hidden />}
              disabled={batchLoading}
              onClick={() => setBatchDialog('delete')}
            >
              {t('recruit.action.batchDelete')}
            </Button>
          </SelectionBar>
        ) : undefined
      }
    >
      <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column', gap: 1 }}>
        {loadFailed && <LoadErrorAlert onRetry={retry} />}
        <Box sx={{ flex: 1, minHeight: 280 }}>
          <DataTable
            rows={rows}
            columns={columns}
            checkboxSelection={canEdit}
            rowSelectionModel={selection}
            onRowSelectionModelChange={setSelection}
            onRowClick={({ row }) => setDrawerId(row.id)}
            loading={isLoading}
            rowCount={total}
            paginationMode="server"
            paginationModel={paginationModel}
            onPaginationModelChange={setPaginationModel}
            sortingMode="server"
            sortModel={sortModel}
            onSortModelChange={(m) => { setSortModel(m); resetPage() }}
            rowHeight={56}
            localeText={{ noRowsLabel: t('recruit.message.noCandidates') }}
          />
        </Box>
      </Box>

      <CandidateDetailDrawer candidateId={drawerId} onClose={() => setDrawerId(null)} />
      {dialog === 'upload' && (
        <ResumeUploadDialog
          onClose={() => setDialog(null)}
          onManual={() => setDialog('manual')}
          onOpenCandidate={(id) => { setDialog(null); setDrawerId(id) }}
        />
      )}
      {dialog === 'manual' && <CandidateFormDialog onClose={() => setDialog(null)} onSaved={(c) => setDrawerId(c.id)} />}
      {dialog === 'batch' && <BatchImportDialog onClose={() => setDialog(null)} onOpenCandidate={(id) => { setDialog(null); setDrawerId(id) }} />}
      {poolTarget && <ToPoolDialog candidate={poolTarget} onClose={() => setPoolTarget(null)} />}
      <ConfirmDialog
        open={!!deleteTarget}
        title={t('recruit.dialog.deleteCandidate')}
        message={t('recruit.dialog.deleteCandidateConfirm', { name: deleteTarget?.name ?? '' })}
        confirmText={t('common.action.delete')}
        confirmColor="error"
        loading={remove.isPending}
        onConfirm={() => deleteTarget && remove.mutate(deleteTarget.id)}
        onCancel={() => setDeleteTarget(null)}
      />
      <Modal
        open={batchDialog === 'toPool'}
        title={t('recruit.batch.toPoolTitle', { count: selectedIds.length })}
        width={360}
        onCancel={batchLoading ? undefined : () => setBatchDialog(null)}
        footer={[
          <Button key="cancel" onClick={() => setBatchDialog(null)} disabled={batchLoading}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" onClick={() => batchPoolForm.submit()} disabled={batchLoading}>{t('recruit.action.toPool')}</Button>,
        ]}
      >
        <Form form={batchPoolForm} layout="vertical" onFinish={handleBatchToPool} initialValues={EMPTY_BATCH_POOL}>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
            <Alert type="info" title={t('recruit.batch.toPoolHint', { count: selectedIds.length })} />
            <Box sx={{ display: 'flex', gap: 2 }}>
              <Box sx={{ flex: 1 }}>
                <Form.Item name="direction" label={t('recruit.field.direction')} style={{ marginBottom: 0 }}>
                  <Select
                    options={[
                      { value: '', label: t('recruit.label.directionAny') },
                      ...RESERVE_DIRECTIONS.map((d) => ({ value: d, label: directionLabel(t, d) })),
                    ]}
                  />
                </Form.Item>
              </Box>
              <Box sx={{ flex: 1 }}>
                <Form.Item name="reason" label={t('recruit.field.reserveReason')} style={{ marginBottom: 0 }}>
                  <Select
                    options={[
                      { value: '', label: t('recruit.label.reasonUnset') },
                      ...RESERVE_REASONS.map((r) => ({ value: r, label: reasonLabel(t, r) })),
                    ]}
                  />
                </Form.Item>
              </Box>
            </Box>
            <Form.Item name="tags" label={t('recruit.field.tags')} style={{ marginBottom: 0 }}>
              <Input placeholder={t('recruit.placeholder.tags')} />
            </Form.Item>
            <Form.Item name="note" label={t('recruit.field.poolNote')} style={{ marginBottom: 0 }}>
              <Input.TextArea autoSize={{ minRows: 2 }} />
            </Form.Item>
          </Box>
        </Form>
      </Modal>
      <ConfirmDialog
        open={batchDialog === 'delete'}
        title={t('recruit.batch.deleteTitle')}
        message={t('recruit.batch.deleteConfirm', { count: selectedIds.length })}
        confirmText={t('common.action.delete')}
        confirmColor="error"
        loading={batchLoading}
        onConfirm={handleBatchDelete}
        onCancel={() => setBatchDialog(null)}
      />
    </ListPageShell>
  )
}
