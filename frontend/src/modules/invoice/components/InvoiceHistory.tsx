import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import dayjs from 'dayjs'
import { Alert, Button, Form, Input, Modal, Select, Tag, Tooltip } from 'antd'
import {
  CopyOutlined as CopyIcon, DownloadOutlined as DownloadIcon, LinkOutlined as LinkIcon,
  ReloadOutlined as RefreshIcon, StopOutlined as VoidIcon,
} from '@ant-design/icons'
import type { ColumnDef, SortModel } from '@/components/table/types'
import { DataTable, InfoHint, ListPageShell, useToast, DEFAULT_PAGE_SIZE } from '@/components'
import { FilterInput, FilterSelect } from '@/components/antd/FilterControls'
import { Box, Text } from '@/ui'
import { useAuthStore } from '@/store/authStore'
import { useDebouncedValue } from '@/hooks/useDebouncedValue'
import { apiErrorMessage } from '@/utils/apiError'
import { sortParams } from '@/utils/tableSort'
import { exportToExcel } from '@/utils/importFile'
import { projectApi } from '@/modules/project/api'
import { downloadInvoicePdf, invoiceApi, type Invoice } from '../api'
import { formatMoney } from '../calc'

// onCopy: start a new invoice from this one (the page opens the issue tab filled in).
export function InvoiceHistory({ onCopy }: { onCopy?: (inv: Invoice) => void }) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const canVoid = useAuthStore((s) => s.hasPermission('invoice:void'))
  const canIssue = useAuthStore((s) => s.hasPermission('invoice:create'))
  const canEditProjects = useAuthStore((s) => s.hasPermission('project:edit'))
  const canLinkProject = canIssue || canEditProjects

  const [keyword, setKeyword] = useState('')
  const debouncedKeyword = useDebouncedValue(keyword)
  const [status, setStatus] = useState('')
  const [projectId, setProjectId] = useState<number | null>(null)
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: DEFAULT_PAGE_SIZE })
  const [sortModel, setSortModel] = useState<SortModel>([])
  const [voiding, setVoiding] = useState<Invoice | null>(null)
  // Each dialog holds its own values: the project an invoice is filed under, and why it is voided.
  const [linkForm] = Form.useForm<{ project_id: number | null }>()
  const [voidForm] = Form.useForm<{ reason: string }>()
  // The reason the void button waits for: the form's own value, told one task late, so the empty start answers first.
  const reason = Form.useWatch('reason', voidForm) ?? ''
  // An issued invoice can still be filed under its project afterwards (or taken back out); its Bill To never changes.
  const [linking, setLinking] = useState<Invoice | null>(null)

  const { data, isFetching } = useQuery({
    queryKey: ['invoices', 'list', debouncedKeyword, status, projectId, paginationModel, sortModel],
    queryFn: () => invoiceApi.list({
      ...sortParams(sortModel),
      page: paginationModel.page + 1,
      page_size: paginationModel.pageSize,
      status: status || undefined,
      keyword: debouncedKeyword || undefined,
      project_id: projectId ?? undefined,
    }),
    placeholderData: keepPreviousData,
  })
  const { data: projectsData } = useQuery({
    queryKey: ['projects', 'invoice-history'],
    queryFn: () => projectApi.list({ page: 1, page_size: 200 }),
  })
  const projects = useMemo(() => (projectsData?.success ? projectsData.data.items : []), [projectsData])
  // The picker offers the projects the caller can see; an invoice whose project is out of that list still shows its own.
  const projectPicker = useMemo(() => {
    const options = projects.map((p) => ({ id: p.id, name: p.name }))
    if (linking?.project_id && !options.some((o) => o.id === linking.project_id)) {
      options.push({ id: linking.project_id, name: linking.project_name })
    }
    return options
  }, [projects, linking])

  const rows = data?.success ? data.data.items : []
  const total = data?.success ? data.data.total : 0
  const [exporting, setExporting] = useState(false)

  const handleExport = async () => {
    setExporting(true)
    try {
      const res = await invoiceApi.list({
        page: 1,
        page_size: 100,
        status: status || undefined,
        keyword: debouncedKeyword || undefined,
        project_id: projectId ?? undefined,
      })
      const list = res.success ? res.data.items : []
      await exportToExcel(
        `invoices_${new Date().toISOString().slice(0, 10)}.xlsx`,
        [
          { header: t('invoice.column.invoiceNo'), value: (r) => r.invoice_no },
          { header: t('invoice.column.date'), value: (r) => r.invoice_date },
          { header: t('invoice.column.customer'), value: (r) => r.bill_to_name },
          { header: t('invoice.column.project'), value: (r) => r.project_name || '' },
          { header: t('invoice.column.currency'), value: (r) => r.currency },
          { header: t('invoice.column.total'), value: (r) => formatMoney(r.currency, Math.round(r.total * 100)) },
          { header: t('invoice.column.status'), value: (r) => t(`invoice.status.${r.status}`, { defaultValue: r.status }) },
          { header: t('invoice.column.createdBy'), value: (r) => r.created_by_name || '' },
          { header: t('invoice.column.createdAt'), value: (r) => dayjs(r.created_at).format('YYYY-MM-DD HH:mm') },
        ],
        list,
      )
    } catch (e) {
      toast.error(apiErrorMessage(e, t('common.toast.actionFailed')))
    } finally {
      setExporting(false)
    }
  }

  const voidMutation = useMutation({
    mutationFn: ({ id, reason }: { id: number; reason: string }) => invoiceApi.void(id, reason),
    onSuccess: () => {
      toast.success(t('invoice.toast.voidSuccess'))
      queryClient.invalidateQueries({ queryKey: ['invoices'] })
      setVoiding(null)
      voidForm.setFieldsValue({ reason: '' })
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('invoice.toast.voidFailed'))),
  })

  const download = (inv: Invoice) =>
    downloadInvoicePdf(inv.id, inv.invoice_no).catch(() => toast.error(t('invoice.toast.downloadFailed')))

  const linkMutation = useMutation({
    mutationFn: ({ id, projectID }: { id: number; projectID: number | null }) => invoiceApi.setProject(id, projectID),
    onSuccess: () => {
      toast.success(t('invoice.toast.projectLinked'))
      queryClient.invalidateQueries({ queryKey: ['invoices'] })
      setLinking(null)
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('invoice.toast.linkProjectFailed'))),
  })

  const openLink = (inv: Invoice) => {
    setLinking(inv)
    linkForm.setFieldsValue({ project_id: inv.project_id ?? null })
  }

  const columns: ColumnDef<Invoice>[] = useMemo(() => [
    { field: 'invoice_no', headerName: t('invoice.column.invoiceNo'), width: 135 },
    { field: 'invoice_date', headerName: t('invoice.column.date'), width: 105 },
    { field: 'bill_to_name', headerName: t('invoice.column.customer'), flex: 1, minWidth: 200, sortable: false },
    // Which project the invoice was issued for; empty for the ones issued without one.
    { field: 'project_name', headerName: t('invoice.column.project'), width: 180, sortable: false },
    { field: 'currency', headerName: t('invoice.column.currency'), width: 76 },
    {
      field: 'total', headerName: t('invoice.column.total'), width: 130, align: 'right', headerAlign: 'right',
      valueGetter: (_, row) => formatMoney(row.currency, Math.round(row.total * 100)),
    },
    {
      field: 'status', headerName: t('invoice.column.status'), width: 96,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Tag color={params.row.status === 'void' ? 'error' : 'success'}>{t(`invoice.status.${params.row.status}`)}</Tag>
        </Box>
      ),
    },
    { field: 'created_by_name', headerName: t('invoice.column.createdBy'), width: 110, sortable: false },
    {
      field: 'created_at', headerName: t('invoice.column.createdAt'), width: 148,
      valueGetter: (_, row) => dayjs(row.created_at).format('YYYY-MM-DD HH:mm'),
    },
    {
      field: 'actions', headerName: t('invoice.column.actions'), width: 136, sortable: false,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Button
            type="text" size="small" title={t('invoice.action.download')} aria-label={t('invoice.action.download')}
            icon={<DownloadIcon aria-hidden />} onClick={() => download(params.row)}
          />
          {onCopy && (
            <Button
              type="text" size="small" title={t('invoice.action.copy')} aria-label={t('invoice.action.copy')}
              icon={<CopyIcon aria-hidden />} onClick={() => onCopy(params.row)}
            />
          )}
          {canVoid && params.row.status === 'issued' && (
            <Button
              type="text" size="small" danger title={t('invoice.action.void')} aria-label={t('invoice.action.void')}
              icon={<VoidIcon aria-hidden />} onClick={() => setVoiding(params.row)}
            />
          )}
          {canLinkProject && (
            <Button
              type="text" size="small" title={t('invoice.action.linkProject')} aria-label={t('invoice.action.linkProject')}
              icon={<LinkIcon aria-hidden />} onClick={() => openLink(params.row)}
            />
          )}
        </Box>
      ),
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
  ], [t, canVoid, canLinkProject, onCopy])

  return (
    <>
      <ListPageShell
        filters={
          <>
            <FilterInput
              size="small" label={t('invoice.field.keyword')} value={keyword}
              onChange={(e) => { setKeyword(e.target.value); setPaginationModel((m) => ({ ...m, page: 0 })) }}
              style={{ width: 180 }}
            />
            {/* The filter row keeps one control height, so the name of a filter is on the control itself. */}
            <FilterSelect
              label={t('invoice.column.status')} value={status} style={{ width: 120 }}
              onChange={(value: string) => { setStatus(value); setPaginationModel((m) => ({ ...m, page: 0 })) }}
              options={[
                { value: '', label: t('invoice.status.all') },
                { value: 'issued', label: t('invoice.status.issued') },
                { value: 'void', label: t('invoice.status.void') },
              ]}
            />
            {/* One invoice can only be issued for one project, so this narrows the list to that project's invoices. */}
            <FilterSelect
              label={t('invoice.column.project')} style={{ width: 180 }}
              value={projectId ?? undefined} allowClear showSearch={{ optionFilterProp: 'label' }}
              onChange={(value?: number) => { setProjectId(value ?? null); setPaginationModel((m) => ({ ...m, page: 0 })) }}
              options={projects.map((p) => ({ value: p.id, label: p.name }))}
            />
          </>
        }
        actions={
          <>
            <Tooltip title={t('common.action.refresh')}>
              <Button
                type="text" size="small" aria-label={t('common.action.refresh')} icon={<RefreshIcon aria-hidden />}
                onClick={() => queryClient.invalidateQueries({ queryKey: ['invoices'] })}
              />
            </Tooltip>
            <Button icon={<DownloadIcon aria-hidden />} onClick={handleExport} disabled={exporting}>
              {t('common.action.export')}
            </Button>
          </>
        }
      >
        <DataTable
          rows={rows} columns={columns} loading={isFetching}
          rowCount={total} paginationMode="server"
          paginationModel={paginationModel} onPaginationModelChange={setPaginationModel}
          sortingMode="server"
          sortModel={sortModel}
          onSortModelChange={(model) => { setSortModel(model); setPaginationModel(m => ({ ...m, page: 0 })) }}
          localeText={{ noRowsLabel: t('invoice.message.noInvoices') }}
        />
      </ListPageShell>

      <Modal
        open={!!linking}
        title={
          <Box sx={{ display: 'flex', alignItems: 'center' }}>
            {t('invoice.dialog.linkProjectTitle', { no: linking?.invoice_no })}
            <InfoHint title={t('invoice.dialog.linkProjectHint')} />
          </Box>
        }
        width={480}
        onCancel={() => setLinking(null)}
        footer={[
          <Button key="cancel" onClick={() => setLinking(null)}>{t('common.action.cancel')}</Button>,
          <Button
            key="ok" type="primary" disabled={linkMutation.isPending}
            onClick={() => linkForm.submit()}
          >
            {t('common.action.save')}
          </Button>,
        ]}
      >
        <Text variant="body2" sx={{ mb: 2 }} color="text.secondary">
          {linking?.bill_to_name}
        </Text>
        <Form
          form={linkForm}
          layout="vertical"
          onFinish={(values) => linking && linkMutation.mutate({ id: linking.id, projectID: values.project_id ?? null })}
          initialValues={{ project_id: null }}
        >
          <Form.Item name="project_id" label={t('invoice.field.project')}>
            <Select
              allowClear showSearch={{ optionFilterProp: 'label' }}
              notFoundContent={t('invoice.field.projectNoOption')}
              options={projectPicker.map((o) => ({ value: o.id, label: o.name }))}
            />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        open={!!voiding}
        title={t('invoice.dialog.voidTitle', { no: voiding?.invoice_no })}
        width={480}
        onCancel={() => setVoiding(null)}
        footer={[
          <Button key="cancel" onClick={() => setVoiding(null)}>{t('common.action.cancel')}</Button>,
          <Button
            key="ok" type="primary" danger disabled={!reason.trim() || voidMutation.isPending}
            onClick={() => voidForm.submit()}
          >
            {t('invoice.action.void')}
          </Button>,
        ]}
      >
        <Alert type="warning" style={{ marginBottom: 16 }} title={t('invoice.dialog.voidWarning')} />
        <Text variant="body2" sx={{ mb: 1 }}>{voiding?.bill_to_name}</Text>
        <Form
          form={voidForm}
          layout="vertical"
          onFinish={(values) => voiding && voidMutation.mutate({ id: voiding.id, reason: values.reason })}
          initialValues={{ reason: '' }}
        >
          <Form.Item name="reason" label={t('invoice.field.reason')} required>
            <Input.TextArea autoFocus autoSize={{ minRows: 2 }} maxLength={500} />
          </Form.Item>
        </Form>
      </Modal>
    </>
  )
}
