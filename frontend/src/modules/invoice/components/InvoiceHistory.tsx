import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import dayjs from 'dayjs'
import {
  Alert, Autocomplete, Box, Button, Chip, Dialog, DialogActions, DialogContent, DialogTitle, IconButton, InputAdornment, MenuItem, TextField, Tooltip, Typography,
} from '@mui/material'
import { Block as VoidIcon, ContentCopy as CopyIcon, Download as DownloadIcon, Link as LinkIcon, Refresh as RefreshIcon, Search as SearchIcon } from '@mui/icons-material'
import { GridColDef, type GridSortModel } from '@mui/x-data-grid'
import { DataTable, InfoHint, ListPageShell, useToast, DEFAULT_PAGE_SIZE } from '@/components'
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
  const [sortModel, setSortModel] = useState<GridSortModel>([])
  const [voiding, setVoiding] = useState<Invoice | null>(null)
  const [reason, setReason] = useState('')
  // An issued invoice can still be filed under its project afterwards (or taken back out); its Bill To never changes.
  const [linking, setLinking] = useState<Invoice | null>(null)
  const [linkProjectID, setLinkProjectID] = useState<number | null>(null)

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
  const selectedProject = useMemo(() => projects.find((p) => p.id === projectId) ?? null, [projects, projectId])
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
      setReason('')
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
    setLinkProjectID(inv.project_id ?? null)
  }

  const columns: GridColDef<Invoice>[] = useMemo(() => [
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
          <Chip size="small" label={t(`invoice.status.${params.row.status}`)} color={params.row.status === 'void' ? 'error' : 'success'} />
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
          <IconButton size="small" title={t('invoice.action.download')} aria-label={t('invoice.action.download')} onClick={() => download(params.row)}>
            <DownloadIcon fontSize="small" />
          </IconButton>
          {onCopy && (
            <IconButton size="small" title={t('invoice.action.copy')} aria-label={t('invoice.action.copy')} onClick={() => onCopy(params.row)}>
              <CopyIcon fontSize="small" />
            </IconButton>
          )}
          {canVoid && params.row.status === 'issued' && (
            <IconButton size="small" color="error" title={t('invoice.action.void')} aria-label={t('invoice.action.void')} onClick={() => setVoiding(params.row)}>
              <VoidIcon fontSize="small" />
            </IconButton>
          )}
          {canLinkProject && (
            <IconButton size="small" title={t('invoice.action.linkProject')} aria-label={t('invoice.action.linkProject')} onClick={() => openLink(params.row)}>
              <LinkIcon fontSize="small" />
            </IconButton>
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
            <TextField
              size="small" placeholder={t('invoice.field.keyword')} value={keyword}
              onChange={(e) => { setKeyword(e.target.value); setPaginationModel((m) => ({ ...m, page: 0 })) }}
              sx={{ width: 180 }}
              slotProps={{ input: { startAdornment: <InputAdornment position="start"><SearchIcon /></InputAdornment> } }}
            />
            <TextField
              select size="small" label={t('invoice.column.status')} value={status} sx={{ width: 120 }}
              onChange={(e) => { setStatus(e.target.value); setPaginationModel((m) => ({ ...m, page: 0 })) }}
              slotProps={{ select: { displayEmpty: true }, inputLabel: { shrink: true } }}
            >
              <MenuItem value="">{t('invoice.status.all')}</MenuItem>
              <MenuItem value="issued">{t('invoice.status.issued')}</MenuItem>
              <MenuItem value="void">{t('invoice.status.void')}</MenuItem>
            </TextField>
            {/* One invoice can only be issued for one project, so this narrows the list to that project's invoices. */}
            <Autocomplete
              size="small" sx={{ width: 180 }} options={projects} value={selectedProject}
              getOptionLabel={(p) => p.name} isOptionEqualToValue={(a, b) => a.id === b.id}
              onChange={(_, p) => { setProjectId(p?.id ?? null); setPaginationModel((m) => ({ ...m, page: 0 })) }}
              renderInput={(params) => <TextField {...params} label={t('invoice.column.project')} />}
            />
          </>
        }
        actions={
          <>
            <Tooltip title={t('common.action.refresh')}>
              <IconButton size="small" onClick={() => queryClient.invalidateQueries({ queryKey: ['invoices'] })} aria-label={t('common.action.refresh')}>
                <RefreshIcon fontSize="small" />
              </IconButton>
            </Tooltip>
            <Button variant="outlined" startIcon={<DownloadIcon />} onClick={handleExport} disabled={exporting}>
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

      <Dialog open={!!linking} onClose={() => setLinking(null)} maxWidth="sm" fullWidth>
        <DialogTitle sx={{ display: 'flex', alignItems: 'center' }}>
          {t('invoice.dialog.linkProjectTitle', { no: linking?.invoice_no })}
          <InfoHint title={t('invoice.dialog.linkProjectHint')} />
        </DialogTitle>
        <DialogContent>
          <Typography variant="body2" sx={{ mb: 2 }} color="text.secondary">
            {linking?.bill_to_name}
          </Typography>
          <Autocomplete
            options={projectPicker}
            value={projectPicker.find((o) => o.id === linkProjectID) ?? null}
            getOptionLabel={(o) => o.name}
            isOptionEqualToValue={(a, b) => a.id === b.id}
            noOptionsText={t('invoice.field.projectNoOption')}
            onChange={(_, v) => setLinkProjectID(v?.id ?? null)}
            renderInput={(params) => <TextField {...params} size="small" label={t('invoice.field.project')} />}
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setLinking(null)}>{t('common.action.cancel')}</Button>
          <Button
            variant="contained" disabled={linkMutation.isPending}
            onClick={() => linking && linkMutation.mutate({ id: linking.id, projectID: linkProjectID })}
          >
            {t('common.action.save')}
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog open={!!voiding} onClose={() => setVoiding(null)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('invoice.dialog.voidTitle', { no: voiding?.invoice_no })}</DialogTitle>
        <DialogContent>
          <Alert severity="warning" sx={{ mb: 2 }}>{t('invoice.dialog.voidWarning')}</Alert>
          <Typography variant="body2" sx={{ mb: 1 }}>{voiding?.bill_to_name}</Typography>
          <TextField
            autoFocus required fullWidth multiline minRows={2} label={t('invoice.field.reason')} value={reason}
            onChange={(e) => setReason(e.target.value)} slotProps={{ htmlInput: { maxLength: 500 } }}
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setVoiding(null)}>{t('common.action.cancel')}</Button>
          <Button
            variant="contained" color="error" disabled={!reason.trim() || voidMutation.isPending}
            onClick={() => voiding && voidMutation.mutate({ id: voiding.id, reason })}
          >
            {t('invoice.action.void')}
          </Button>
        </DialogActions>
      </Dialog>
    </>
  )
}
