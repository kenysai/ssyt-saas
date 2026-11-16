import { useState } from 'react'
import { Alert, Badge, Button, Checkbox, Form, Input, Modal, Popover, Select, Tag, Tooltip } from 'antd'
import {
  DeleteOutlined as DeleteIcon, EditOutlined as EditIcon, FileAddOutlined as BatchUploadIcon, FilterOutlined as FilterIcon,
  PlayCircleOutlined as ActivateIcon, ReloadOutlined as RefreshIcon, UploadOutlined as UploadIcon,
} from '@ant-design/icons'
import type { ColumnDef, RowSelection, SortModel } from '@/components/table/types'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, DataTable, ListPageShell, PageStats, SelectionBar, useToast, DEFAULT_PAGE_SIZE } from '@/components'
import { FilterInput, FilterSelect } from '@/components/antd/FilterControls'
import { Box, Field, Text } from '@/ui'
import { useAuthStore } from '@/store/authStore'
import { RESERVE_DIRECTIONS, RESERVE_REASONS, candidateApi, jobApi, poolApi, type Job, type PoolCandidate, type PoolSort } from '../api'
import { BatchImportDialog } from '../components/BatchImportDialog'
import { CandidateDetailDrawer } from '../components/CandidateDetailDrawer'
import { CreatorFilter } from '../components/CreatorFilter'
import { LoadErrorAlert } from '../components/LoadErrorAlert'
import { ResumeUploadDialog } from '../components/ResumeUploadDialog'
import { POOL_DEGREES, degreeLabel, poolAgeLabel } from '../poolUtils'
import { degreeOf } from '../poolMatch'
import { directionLabel, errorMessage, isBrokenResponse, listOf, pageOf, parseTags, reasonLabel, toApiPage } from '../utils'
import { useFormValues } from '@/hooks/useFormValues'

const EMPTY_MORE = { tag: '', degree: '', yearsMin: '', yearsMax: '' }
const MAX_TAGS_SHOWN = 4

interface BatchPoolValues {
  updateDirection: boolean
  direction: string
  updateReason: boolean
  reason: string
  appendTags: boolean
  tags: string
}

const EMPTY_BATCH_POOL: BatchPoolValues = { updateDirection: true, direction: '', updateReason: false, reason: '', appendTags: false, tags: '' }

// The person's name opens the record: a link-looking button, so that it is still found as a button by its name.
const CELL_LINK = { fontSize: 13, fontWeight: 600, height: 'auto', padding: 0, textAlign: 'left' } as const
// A tag wider than its column ends in an ellipsis, the way the chip did; the row's gap sets the spacing.
const TAG = { maxWidth: 84, overflow: 'hidden', textOverflow: 'ellipsis', marginInlineEnd: 0 } as const
const TAG_MORE = { flexShrink: 0, marginInlineEnd: 0 } as const
const CLEAR_LINK = { alignSelf: 'flex-start', padding: 0, height: 'auto' } as const

// The oldest first when the "saved" column is sorted ascending; the newest in the pool first otherwise.
function sortFromModel(model: SortModel): PoolSort {
  return model[0]?.sort === 'asc' ? 'reserved_asc' : 'reserved_desc'
}

// A whole number typed in a box, or undefined when it is empty or not one.
const wholeNumber = (text: string) => (/^\d{1,2}$/.test(text.trim()) ? Number(text.trim()) : undefined)

// The talent pool: the people who were good but had no seat. What was put away (and why) is shown instead of the
// matching score and the stage, which belong to the hiring pipeline.
export function TalentPoolPage() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const canEdit = useAuthStore((s) => s.hasPermission('recruit:edit'))

  const [keyword, setKeyword] = useState('') // what is typed
  const [appliedKeyword, setAppliedKeyword] = useState('') // what was applied (Enter or leaving the box)
  const [direction, setDirection] = useState('')
  const [reason, setReason] = useState('')
  const [creatorIds, setCreatorIds] = useState<string[]>([])
  const [more, setMore] = useState(EMPTY_MORE)
  const [moreOpen, setMoreOpen] = useState(false)
  const [sortModel, setSortModel] = useState<SortModel>([])
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: DEFAULT_PAGE_SIZE })
  const [drawerId, setDrawerId] = useState<number | null>(null)
  const [dialog, setDialog] = useState<'upload' | 'batch' | null>(null)
  const [removeTarget, setRemoveTarget] = useState<PoolCandidate | null>(null)
  const [selection, setSelection] = useState<RowSelection>({ type: 'include', ids: new Set() })
  const selectedIds = Array.from(selection.ids, Number)
  const clearSelection = () => setSelection({ type: 'include', ids: new Set() })
  const [batchDialog, setBatchDialog] = useState<'poolEdit' | 'activate' | null>(null)
  const [batchLoading, setBatchLoading] = useState(false)
  // What a batch edit changes lives in its dialog's form; a tick box is a form control too, so which of the three
  // changes is being made is read from the form as well. The chosen vacancy of the other dialog is in its own form.
  const [poolEditForm] = Form.useForm<BatchPoolValues>()
  const poolEdit = useFormValues(poolEditForm, EMPTY_BATCH_POOL)
  const [activateForm] = Form.useForm<{ job_id: string }>()
  const activateJobId = Form.useWatch('job_id', activateForm) ?? ''
  const { data: openJobsRes } = useQuery({
    queryKey: ['jobs', 'open'],
    queryFn: () => jobApi.list({ status: '招聘中' }),
    enabled: batchDialog === 'activate',
  })
  const openJobs = listOf<Job>(openJobsRes)

  const resetPage = () => {
    setPaginationModel((m) => ({ ...m, page: 0 }))
    clearSelection()
  }
  const applyKeyword = () => {
    if (keyword.trim() === appliedKeyword) return
    setAppliedKeyword(keyword.trim())
    resetPage()
  }
  const updateMore = (patch: Partial<typeof more>) => {
    setMore((m) => ({ ...m, ...patch }))
    resetPage()
  }

  const params = {
    keyword: appliedKeyword,
    direction,
    reserve_reason: reason,
    creator_ids: creatorIds.join(','),
    tag: more.tag.trim(),
    degree: more.degree,
    years_min: wholeNumber(more.yearsMin),
    years_max: wholeNumber(more.yearsMax),
    sort: sortFromModel(sortModel),
  }
  const { data, isLoading, isError } = useQuery({
    queryKey: ['candidates', 'pool', params, paginationModel],
    queryFn: () => poolApi.list({ ...params, page: toApiPage(paginationModel.page), page_size: paginationModel.pageSize }),
    placeholderData: keepPreviousData,
  })
  const { items: rows, total } = pageOf<PoolCandidate>(data)
  const loadFailed = isError || isBrokenResponse(data, 'page')

  // the figures are a convenience: when they cannot be read the list is still there, and they show a dash
  const { data: statsRes } = useQuery({ queryKey: ['candidates', 'pool-stats'], queryFn: poolApi.stats })
  const stats = statsRes?.success === true && statsRes.data && typeof statsRes.data === 'object' ? statsRes.data : undefined
  const figure = (n: number | undefined) => (typeof n === 'number' ? n : '—')

  const moreActive = (more.tag.trim() ? 1 : 0) + (more.degree ? 1 : 0) + (more.yearsMin.trim() ? 1 : 0) + (more.yearsMax.trim() ? 1 : 0)
  const filtered = !!(appliedKeyword || direction || reason || creatorIds.length || moreActive)
  const clearMore = () => { setMore(EMPTY_MORE); resetPage() }
  const clearAll = () => {
    setKeyword(''); setAppliedKeyword(''); setDirection(''); setReason(''); setCreatorIds([]); setMore(EMPTY_MORE); resetPage()
  }

  const handleBatchPoolEdit = async (values: BatchPoolValues) => {
    if (!values.updateDirection && !values.updateReason && !values.appendTags) {
      return
    }
    setBatchLoading(true)
    try {
      const addTags = values.appendTags ? parseTags(values.tags) : []
      const results = await Promise.allSettled(
        selectedIds.map((id) => {
          const existing = rows.find((r) => r.id === id)
          const mergedTags = values.appendTags
            ? Array.from(new Set([...(existing?.reserve_tags ?? []), ...addTags]))
            : undefined
          return poolApi.edit(id, {
            ...(values.updateDirection ? { direction: values.direction } : {}),
            ...(values.updateReason ? { reason: values.reason } : {}),
            ...(mergedTags !== undefined ? { tags: mergedTags } : {}),
          })
        }),
      )
      const done = results.filter((r) => r.status === 'fulfilled').length
      const failed = selectedIds.length - done
      for (const key of ['candidates', 'candidate-timeline']) queryClient.invalidateQueries({ queryKey: [key] })
      setBatchDialog(null)
      clearSelection()
      if (failed > 0) {
        toast.warning(t('recruit.batch.partial', { done, total: selectedIds.length, failed }))
      } else {
        toast.success(t('recruit.batch.poolEditSuccess', { count: done }))
      }
    } finally {
      setBatchLoading(false)
    }
  }

  const handleBatchActivate = async ({ job_id }: { job_id: string }) => {
    if (!job_id) return
    setBatchLoading(true)
    try {
      const payload = { job_id: Number(job_id) }
      const results = await Promise.allSettled(selectedIds.map((id) => candidateApi.recommend(id, payload)))
      const done = results.filter((r) => r.status === 'fulfilled').length
      const failed = selectedIds.length - done
      for (const key of ['candidates', 'jobs', 'project-teams', 'candidate-timeline']) queryClient.invalidateQueries({ queryKey: [key] })
      setBatchDialog(null)
      clearSelection()
      if (failed > 0) {
        toast.warning(t('recruit.batch.partial', { done, total: selectedIds.length, failed }))
      } else {
        toast.success(t('recruit.batch.activateSuccess', { count: done }))
      }
    } finally {
      setBatchLoading(false)
    }
  }

  const remove = useMutation({
    mutationFn: (id: number) => candidateApi.remove(id),
    onSuccess: () => {
      for (const key of ['candidates', 'jobs', 'project-teams']) queryClient.invalidateQueries({ queryKey: [key] })
      setRemoveTarget(null)
      toast.success(t('recruit.toast.deleteSuccess'))
    },
    onError: (err) => {
      setRemoveTarget(null)
      toast.error(errorMessage(t, err, t('recruit.toast.deleteFailed')))
    },
  })

  const columns: ColumnDef<PoolCandidate>[] = [
    {
      field: 'name',
      headerName: t('recruit.column.candidate'),
      width: 155,
      sortable: false,
      renderCell: ({ row }) => (
        <Box sx={{ minWidth: 0, lineHeight: 1.4 }}>
          <Button type="link" style={CELL_LINK} onClick={() => setDrawerId(row.id)}>{row.name}</Button>
          <Text variant="caption" color="text.secondary" component="div" noWrap>
            {[row.phone, row.age != null && t('recruit.label.age', { count: row.age }), row.district_name || row.base_city].filter(Boolean).join(' · ')}
          </Text>
        </Box>
      ),
    },
    {
      field: 'reserve_direction',
      headerName: t('recruit.pool.column.directionTags'),
      flex: 1.3,
      minWidth: 220,
      sortable: false,
      renderCell: ({ row }) => {
        const tags = Array.isArray(row.reserve_tags) ? row.reserve_tags : []
        return (
          <Box sx={{ minWidth: 0, lineHeight: 1.4 }}>
            <Text variant="body2" noWrap>{row.reserve_direction ? directionLabel(t, row.reserve_direction) : '—'}</Text>
            {tags.length > 0 && (
              <Box sx={{ display: 'flex', gap: 0.5, mt: 0.25, flexWrap: 'nowrap', overflow: 'hidden' }}>
                {tags.slice(0, MAX_TAGS_SHOWN).map((tag) => <Tag key={tag} variant="outlined" title={tag} style={TAG}>{tag}</Tag>)}
                {tags.length > MAX_TAGS_SHOWN && <Tag variant="outlined" style={TAG_MORE}>{`+${tags.length - MAX_TAGS_SHOWN}`}</Tag>}
              </Box>
            )}
          </Box>
        )
      },
    },
    {
      field: 'years_of_experience',
      headerName: t('recruit.pool.column.yearsDegree'),
      width: 100,
      sortable: false,
      renderCell: ({ row }) => (
        <Box sx={{ lineHeight: 1.4 }}>
          <Text variant="body2">{row.years_of_experience != null ? t('recruit.label.yearsOfExperience', { count: row.years_of_experience }) : '—'}</Text>
          <Text variant="caption" color="text.secondary">{degreeLabel(t, degreeOf(row.education)) || '—'}</Text>
        </Box>
      ),
    },
    { field: 'expected_salary', headerName: t('recruit.column.expectedSalary'), width: 100, sortable: false, valueGetter: (v: string) => v || '—' },
    {
      field: 'reserve_reason',
      headerName: t('recruit.pool.column.reason'),
      flex: 1,
      minWidth: 150,
      sortable: false,
      renderCell: ({ row }) => (
        <Box sx={{ minWidth: 0, lineHeight: 1.4 }}>
          <Text variant="body2" noWrap>{row.reserve_reason ? reasonLabel(t, row.reserve_reason) : t('recruit.label.pool')}</Text>
          {row.reserve_note && <Text variant="caption" color="text.secondary" noWrap component="div" title={row.reserve_note}>{row.reserve_note}</Text>}
        </Box>
      ),
    },
    {
      field: 'reserved_at',
      headerName: t('recruit.pool.column.saved'),
      width: 96,
      renderCell: ({ row }) => <Text variant="body2">{poolAgeLabel(t, row.reserved_at) || '—'}</Text>,
    },
    {
      field: 'created_by_name',
      headerName: t('recruit.pool.column.owner'),
      width: 90,
      sortable: false,
      valueGetter: (v: string | null) => v || '—',
    },
    ...(canEdit ? [{
      field: 'actions',
      headerName: t('common.label.actions'),
      width: 56,
      sortable: false,
      renderCell: ({ row }: { row: PoolCandidate }) => (
        <Box>
          <Tooltip title={t('recruit.pool.remove')}>
            <Button type="text" size="small" danger icon={<DeleteIcon aria-hidden />} aria-label={`${t('recruit.pool.remove')} ${row.name}`} onClick={() => setRemoveTarget(row)} />
          </Tooltip>
        </Box>
      ),
    } satisfies ColumnDef<PoolCandidate>] : []),
  ]

  const empty = !isLoading && !loadFailed && total === 0

  return (
    <ListPageShell
      actions={
        <>
          <Tooltip title={t('common.action.refresh')}>
            <Button type="text" size="small" onClick={() => queryClient.invalidateQueries({ queryKey: ['candidates'] })} aria-label={t('common.action.refresh')} icon={<RefreshIcon aria-hidden />} />
          </Tooltip>
          {canEdit && (
            <Button icon={<BatchUploadIcon aria-hidden />} onClick={() => setDialog('batch')}>
              {t('recruit.pool.action.batchUpload')}
            </Button>
          )}
          {canEdit && (
            <Button type="primary" icon={<UploadIcon aria-hidden />} onClick={() => setDialog('upload')}>
              {t('recruit.pool.action.upload')}
            </Button>
          )}
        </>
      }
      filters={
        <>
          <FilterInput
            label={t('recruit.pool.filter.keyword')}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onBlur={applyKeyword}
            onKeyDown={(e) => e.key === 'Enter' && applyKeyword()}
            style={{ width: 200 }}
          />
          <FilterSelect
            label={t('recruit.field.direction')}
            value={direction}
            onChange={(value: string) => { setDirection(value); resetPage() }}
            options={[
              { value: '', label: t('recruit.pool.filter.allDirections') },
              ...RESERVE_DIRECTIONS.map((d) => ({ value: d, label: directionLabel(t, d) })),
            ]}
            style={{ width: 120 }}
          />
          <FilterSelect
            label={t('recruit.field.reserveReason')}
            value={reason}
            onChange={(value: string) => { setReason(value); resetPage() }}
            options={[
              { value: '', label: t('recruit.pool.filter.allReasons') },
              ...RESERVE_REASONS.map((r) => ({ value: r, label: reasonLabel(t, r) })),
            ]}
            style={{ width: 130 }}
          />
          <CreatorFilter value={creatorIds} onChange={(ids) => { setCreatorIds(ids); resetPage() }} />
          <Badge dot={moreActive > 0} color="blue">
            <Popover
              open={moreOpen}
              onOpenChange={setMoreOpen}
              trigger="click"
              placement="bottomLeft"
              content={
                <Box sx={{ width: 320, display: 'flex', flexDirection: 'column', gap: 2 }}>
                  <Field label={t('recruit.pool.filter.tag')}>
                    <Input value={more.tag} onChange={(e) => updateMore({ tag: e.target.value })} />
                  </Field>
                  <Field label={t('recruit.pool.filter.degree')}>
                    <Select
                      value={more.degree}
                      onChange={(value: string) => updateMore({ degree: value })}
                      options={[
                        { value: '', label: t('recruit.pool.filter.anyDegree') },
                        ...POOL_DEGREES.map((d) => ({ value: d, label: degreeLabel(t, d) })),
                      ]}
                    />
                  </Field>
                  <Box sx={{ display: 'flex', gap: 1, alignItems: 'flex-start' }}>
                    <Field label={t('recruit.pool.filter.yearsMin')} sx={{ flex: 1 }}>
                      <Input value={more.yearsMin} onChange={(e) => updateMore({ yearsMin: e.target.value })} inputMode="numeric" />
                    </Field>
                    <Field label={t('recruit.pool.filter.yearsMax')} sx={{ flex: 1 }}>
                      <Input value={more.yearsMax} onChange={(e) => updateMore({ yearsMax: e.target.value })} inputMode="numeric" />
                    </Field>
                  </Box>
                  <Button type="link" style={CLEAR_LINK} onClick={clearMore}>
                    {t('recruit.action.clearFilters')}
                  </Button>
                </Box>
              }
            >
              <Button icon={<FilterIcon aria-hidden />} aria-expanded={moreOpen}>{t('recruit.pool.filter.more')}</Button>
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
              icon={<EditIcon aria-hidden />}
              disabled={batchLoading}
              onClick={() => {
                poolEditForm.resetFields()
                setBatchDialog('poolEdit')
              }}
            >
              {t('recruit.action.batchPoolEdit')}
            </Button>
            <Button
              size="small"
              icon={<ActivateIcon aria-hidden />}
              disabled={batchLoading}
              onClick={() => { activateForm.resetFields(); setBatchDialog('activate') }}
            >
              {t('recruit.action.batchActivate')}
            </Button>
          </SelectionBar>
        ) : undefined
      }
    >
      <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column', gap: 1 }}>
        <Box sx={{ flexShrink: 0 }}>
          <PageStats
            items={[
              { label: t('recruit.pool.stat.total'), value: figure(stats?.total) },
              { label: t('recruit.pool.stat.monthNew'), value: figure(stats?.monthly_new) },
              { label: t('recruit.pool.stat.monthActivated'), value: figure(stats?.monthly_activated) },
            ]}
          />
        </Box>
        {loadFailed && <LoadErrorAlert onRetry={() => queryClient.invalidateQueries({ queryKey: ['candidates'] })} />}
        {empty ? (
          <Box sx={{ flex: 1, minHeight: 280, display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
            {filtered ? (
              <Alert type="info" action={<Button size="small" onClick={clearAll}>{t('recruit.action.clearFilters')}</Button>} title={t('recruit.pool.emptyFiltered')} />
            ) : (
              <Box sx={{ textAlign: 'center' }}>
                <Text variant="body1" color="text.secondary">{t('recruit.pool.empty')}</Text>
                {canEdit && <Button style={{ marginTop: 12 }} icon={<UploadIcon aria-hidden />} onClick={() => setDialog('upload')}>{t('recruit.pool.action.goUpload')}</Button>}
              </Box>
            )}
          </Box>
        ) : (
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
            />
          </Box>
        )}
      </Box>

      <CandidateDetailDrawer candidateId={drawerId} onClose={() => setDrawerId(null)} />
      {dialog === 'upload' && (
        <ResumeUploadDialog defaultScope="pool" onClose={() => setDialog(null)} onOpenCandidate={(id) => { setDialog(null); setDrawerId(id) }} />
      )}
      {dialog === 'batch' && (
        <BatchImportDialog defaultScope="pool" onClose={() => setDialog(null)} onOpenCandidate={(id) => { setDialog(null); setDrawerId(id) }} />
      )}
      <ConfirmDialog
        open={!!removeTarget}
        title={t('recruit.pool.removeTitle')}
        message={t('recruit.pool.removeConfirm', { name: removeTarget?.name ?? '' })}
        confirmText={t('recruit.pool.remove')}
        confirmColor="error"
        loading={remove.isPending}
        onConfirm={() => removeTarget && remove.mutate(removeTarget.id)}
        onCancel={() => setRemoveTarget(null)}
      />
      <Modal
        open={batchDialog === 'poolEdit'}
        title={t('recruit.batch.poolEditTitle', { count: selectedIds.length })}
        width={360}
        onCancel={batchLoading ? undefined : () => setBatchDialog(null)}
        footer={[
          <Button key="cancel" onClick={() => setBatchDialog(null)} disabled={batchLoading}>{t('common.action.cancel')}</Button>,
          <Button
            key="save"
            type="primary"
            onClick={() => poolEditForm.submit()}
            disabled={batchLoading || (!poolEdit.updateDirection && !poolEdit.updateReason && !poolEdit.appendTags)}
          >
            {t('common.action.save')}
          </Button>,
        ]}
      >
        <Form form={poolEditForm} layout="vertical" onFinish={handleBatchPoolEdit} initialValues={EMPTY_BATCH_POOL}>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
            <Alert type="info" title={t('recruit.batch.poolEditHint')} />
            <Form.Item name="updateDirection" valuePropName="checked" noStyle>
              <Checkbox>{t('recruit.batch.updateDirection')}</Checkbox>
            </Form.Item>
            {poolEdit.updateDirection && (
              <Form.Item name="direction" label={t('recruit.field.direction')} style={{ marginBottom: 0 }}>
                <Select
                  options={[
                    { value: '', label: t('recruit.label.directionAny') },
                    ...RESERVE_DIRECTIONS.map((d) => ({ value: d, label: directionLabel(t, d) })),
                  ]}
                />
              </Form.Item>
            )}
            <Form.Item name="updateReason" valuePropName="checked" noStyle>
              <Checkbox>{t('recruit.batch.updateReason')}</Checkbox>
            </Form.Item>
            {poolEdit.updateReason && (
              <Form.Item name="reason" label={t('recruit.field.reserveReason')} style={{ marginBottom: 0 }}>
                <Select
                  options={[
                    { value: '', label: t('recruit.label.reasonUnset') },
                    ...RESERVE_REASONS.map((r) => ({ value: r, label: reasonLabel(t, r) })),
                  ]}
                />
              </Form.Item>
            )}
            <Form.Item name="appendTags" valuePropName="checked" noStyle>
              <Checkbox>{t('recruit.batch.appendTags')}</Checkbox>
            </Form.Item>
            {poolEdit.appendTags && (
              <Form.Item name="tags" label={t('recruit.field.tags')} style={{ marginBottom: 0 }}>
                <Input placeholder={t('recruit.placeholder.tags')} />
              </Form.Item>
            )}
          </Box>
        </Form>
      </Modal>
      <Modal
        open={batchDialog === 'activate'}
        title={t('recruit.batch.activateTitle', { count: selectedIds.length })}
        width={360}
        onCancel={batchLoading ? undefined : () => setBatchDialog(null)}
        footer={[
          <Button key="cancel" onClick={() => setBatchDialog(null)} disabled={batchLoading}>{t('common.action.cancel')}</Button>,
          <Button key="submit" type="primary" onClick={() => activateForm.submit()} disabled={batchLoading || !activateJobId}>{t('recruit.action.activate')}</Button>,
        ]}
      >
        <Form form={activateForm} layout="vertical" onFinish={handleBatchActivate} initialValues={{ job_id: '' }}>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
            <Alert type="info" title={t('recruit.batch.activateHint', { count: selectedIds.length })} />
            <Form.Item name="job_id" label={t('recruit.field.job_id')} style={{ marginBottom: 0 }}>
              <Select
                options={[
                  { value: '', label: t('recruit.label.noJob') },
                  ...openJobs.map((j) => ({ value: String(j.id), label: j.title })),
                ]}
              />
            </Form.Item>
          </Box>
        </Form>
      </Modal>
    </ListPageShell>
  )
}
