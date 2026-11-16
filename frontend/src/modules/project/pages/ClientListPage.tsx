import { useState, useMemo, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Form, Input, Modal, Tooltip } from 'antd'
import {
  PlusOutlined as AddIcon,
  EditOutlined as EditIcon,
  DeleteOutlined as DeleteIcon,
  UploadOutlined as UploadIcon,
  DownloadOutlined as DownloadIcon,
  ReloadOutlined as RefreshIcon,
} from '@ant-design/icons'
import type { ColumnDef, SortModel } from '@/components/table/types'
import { Box } from '@/ui'
import { useQuery, useMutation, useQueryClient, keepPreviousData } from '@tanstack/react-query'
import { clientApi, type Client, type CreateClientRequest, type ImportClientRow, type ImportClientResult, type ImportClientResultRow } from '../api'
import { useToast, ConfirmDialog, ImportDialog, DataTable, ListPageShell, DEFAULT_PAGE_SIZE } from '@/components'
import { FilterBar } from '@/components/antd/FilterBar'
import { FilterInput } from '@/components/antd/FilterControls'
import { useAuthStore } from '@/store/authStore'
import { useDebouncedValue } from '@/hooks/useDebouncedValue'
import { parseTableFile, cleanText, exportToExcel } from '@/utils/importFile'
import { apiErrorMessage } from '@/utils/apiError'
import { sortParams } from '@/utils/tableSort'

// Two fields to a row from `sm` up, one below it; the address and the notes take a whole row.
const FORM_GRID = { pt: 2, display: 'grid', gridTemplateColumns: { xs: '1fr', sm: 'repeat(2, 1fr)' }, gap: 2 }
// The grid spaces its rows itself, so a form item inside one adds no margin of its own.
const NO_ITEM_MARGIN = { marginBottom: 0 }
const FORM_WIDE = { gridColumn: '1 / -1' }

const EMPTY_CLIENT_FORM = {
  name: '',
  short_name: '',
  industry: '',
  contact_person: '',
  contact_email: '',
  contact_phone: '',
  address: '',
  notes: '',
}

export function ClientListPage({ embedded = false }: { embedded?: boolean }) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: DEFAULT_PAGE_SIZE })
  const [sortModel, setSortModel] = useState<SortModel>([])
  const debouncedSearch = useDebouncedValue(search)
  const [modalOpen, setModalOpen] = useState(false)
  const [editingClient, setEditingClient] = useState<Client | null>(null)
  const [deleteConfirm, setDeleteConfirm] = useState<Client | null>(null)
  // The dialog's values live in the form: it holds them, marks the name when it is empty, and hands over only a
  // filled form.
  const [form] = Form.useForm<typeof EMPTY_CLIENT_FORM>()
  const toast = useToast()
  const queryClient = useQueryClient()
  const hasPermission = useAuthStore(s => s.hasPermission)
  const canCreate = hasPermission('project:create')
  const canEdit = hasPermission('project:edit')
  const canDelete = hasPermission('project:delete')

  const resetPage = () => setPaginationModel(m => ({ ...m, page: 0 }))

  const { data: clientsData, isFetching: loading } = useQuery({
    queryKey: ['clients', debouncedSearch, paginationModel, sortModel],
    queryFn: () => clientApi.list({
      name: debouncedSearch || undefined,
      ...sortParams(sortModel),
      page: paginationModel.page + 1,
      page_size: paginationModel.pageSize,
    }),
    placeholderData: keepPreviousData,
  })
  const clients = clientsData?.success ? clientsData.data.items : []
  const total = clientsData?.success ? clientsData.data.total : 0

  const invalidateClients = () => queryClient.invalidateQueries({ queryKey: ['clients'] })
  const [exporting, setExporting] = useState(false)

  const handleExport = async () => {
    setExporting(true)
    try {
      const res = await clientApi.list({
        name: debouncedSearch || undefined,
        page: 1,
        page_size: 1000,
      })
      const list = res.success ? res.data.items : []
      await exportToExcel(
        `clients_${new Date().toISOString().slice(0, 10)}.xlsx`,
        [
          { header: t('project.client.column.name'), value: (r) => r.name },
          { header: t('project.client.column.shortName'), value: (r) => r.short_name || '' },
          { header: t('project.client.column.industry'), value: (r) => r.industry || '' },
          { header: t('project.client.column.contact'), value: (r) => r.contact_person || '' },
          { header: t('project.client.column.email'), value: (r) => r.contact_email || '' },
          { header: t('project.client.column.phone'), value: (r) => r.contact_phone || '' },
          { header: t('project.client.column.address'), value: (r) => r.address || '' },
          { header: t('project.client.field.notes'), value: (r) => r.notes || '' },
        ],
        list,
      )
    } catch (e) {
      toast.error(apiErrorMessage(e, t('common.toast.actionFailed')))
    } finally {
      setExporting(false)
    }
  }

  const createMutation = useMutation({
    mutationFn: (data: CreateClientRequest) => clientApi.create(data),
    onSuccess: () => {
      toast.success(t('project.client.toast.createSuccess'))
      invalidateClients()
      setModalOpen(false)
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.client.toast.createFailed'))),
  })

  const updateMutation = useMutation({
    mutationFn: (data: { id: number; data: Partial<Client> }) => clientApi.update(data.id, data.data),
    onSuccess: () => {
      toast.success(t('project.client.toast.updateSuccess'))
      invalidateClients()
      setModalOpen(false)
      setEditingClient(null)
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.client.toast.updateFailed'))),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => clientApi.delete(id),
    onSuccess: () => {
      toast.success(t('project.client.toast.deleteSuccess'))
      invalidateClients()
      setDeleteConfirm(null)
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.client.toast.deleteFailed'))),
  })

  const handleOpenModal = useCallback((client?: Client) => {
    if (client) setEditingClient(client)
    else setEditingClient(null)
    // Every opening starts from the row being edited, or from an empty client.
    form.setFieldsValue(client
      ? {
          name: client.name || '',
          short_name: client.short_name || '',
          industry: client.industry || '',
          contact_person: client.contact_person || '',
          contact_email: client.contact_email || '',
          contact_phone: client.contact_phone || '',
          address: client.address || '',
          notes: client.notes || '',
        }
      : EMPTY_CLIENT_FORM)
    setModalOpen(true)
  }, [form])

  const handleSubmit = (values: typeof EMPTY_CLIENT_FORM) => {
    if (editingClient) {
      updateMutation.mutate({ id: editingClient.id, data: values })
    } else {
      createMutation.mutate(values)
    }
  }

  // Batch import
  const [importOpen, setImportOpen] = useState(false)
  const [importRows, setImportRows] = useState<ImportClientRow[]>([])
  const [importFileName, setImportFileName] = useState('')
  const [importResult, setImportResult] = useState<ImportClientResult | null>(null)
  const [importLoading, setImportLoading] = useState(false)
  const [importOverwrite, setImportOverwrite] = useState(false)

  const openImport = () => {
    setImportRows([]); setImportFileName(''); setImportResult(null); setImportOverwrite(false); setImportOpen(true)
  }

  const CLIENT_FIELD_MAP: Record<keyof ImportClientRow, string> = {
    name: 'name', short_name: 'short_name', industry: 'industry', contact_person: 'contact_person',
    contact_email: 'contact_email', contact_phone: 'contact_phone', address: 'address', notes: 'notes',
  }

  const handleImportFile = async (file: File) => {
    setImportFileName(file.name)
    setImportResult(null)
    try {
      const { headers, rows: rawRows } = await parseTableFile(file)
      if (!headers.length || !rawRows.length) { toast.error(t('importDialog.toast.emptyFile')); return }
      const rows: ImportClientRow[] = rawRows
        .map((r) => {
          const row: ImportClientRow = { name: '' }
          for (const key of Object.keys(CLIENT_FIELD_MAP) as (keyof ImportClientRow)[]) {
            const idx = headers.indexOf(CLIENT_FIELD_MAP[key])
            if (idx >= 0 && r[idx]) (row as unknown as Record<string, string>)[key] = cleanText(r[idx])
          }
          return row
        })
        .filter((r) => r.name)
      if (!rows.length) { toast.error(t('importDialog.toast.noData')); return }
      setImportRows(rows)
    } catch {
      toast.error(t('importDialog.toast.parseFailed'))
    }
  }

  const handleImportSubmit = async () => {
    if (!importRows.length) return
    setImportLoading(true)
    try {
      const res = await clientApi.import(importRows, importOverwrite)
      if (res.success && res.data) {
        setImportResult(res.data)
        invalidateClients()
      } else {
        toast.error(t('importDialog.toast.failed'))
      }
    } catch (e) {
      toast.error(apiErrorMessage(e, t('importDialog.toast.requestFailed')))
    } finally {
      setImportLoading(false)
    }
  }

  const columns: ColumnDef[] = useMemo(() => [
    { field: 'name', headerName: t('project.client.column.name'), flex: 1.2, minWidth: 160 },
    { field: 'short_name', headerName: t('project.client.column.shortName'), width: 100 },
    { field: 'industry', headerName: t('project.client.column.industry'), width: 110 },
    { field: 'contact_person', headerName: t('project.client.column.contact'), width: 100 },
    { field: 'contact_email', headerName: t('project.client.column.email'), width: 160 },
    { field: 'contact_phone', headerName: t('project.client.column.phone'), width: 120 },
    { field: 'address', headerName: t('project.client.column.address'), flex: 1.5, minWidth: 180, valueGetter: (value) => value || '-' },
    {
      field: 'actions',
      headerName: t('common.label.actions'),
      width: 80,
      sortable: false,
      renderCell: (params) => (
        <Box>
          {canEdit && (
            <Button
              type="text"
              size="small"
              aria-label={t('common.action.edit')}
              icon={<EditIcon aria-hidden />}
              onClick={() => handleOpenModal(params.row)}
            />
          )}
          {canDelete && (
            <Button
              type="text"
              size="small"
              danger
              aria-label={t('common.action.delete')}
              icon={<DeleteIcon aria-hidden />}
              onClick={() => setDeleteConfirm(params.row)}
            />
          )}
        </Box>
      ),
    },
  ], [t, canEdit, canDelete, handleOpenModal])

  const actions = (
    <>
      <Tooltip title={t('common.action.refresh')}>
        <Button
          type="text"
          size="small"
          onClick={invalidateClients}
          aria-label={t('common.action.refresh')}
          icon={<RefreshIcon aria-hidden />}
        />
      </Tooltip>
      <Button icon={<DownloadIcon aria-hidden />} onClick={handleExport} disabled={exporting}>{t('common.action.export')}</Button>
      {canCreate && (
        <>
          <Button icon={<UploadIcon aria-hidden />} onClick={openImport}>{t('project.client.action.import')}</Button>
          <Button type="primary" icon={<AddIcon aria-hidden />} onClick={() => handleOpenModal()}>{t('project.client.action.add')}</Button>
        </>
      )}
    </>
  )

  const filterNode = (
    <FilterInput
      label={t('project.client.filter.search')}
      size="small"
      value={search}
      onChange={(e) => { setSearch(e.target.value); resetPage() }}
      style={{ width: 200 }}
    />
  )

  return (
    <>
      {embedded ? (
        <Box>
          <FilterBar
            filters={filterNode}
            actions={actions}
          />
          <Box>
            <Box sx={{ height: 480 }}>
              <DataTable
                rows={clients}
                columns={columns}
                rowCount={total}
                paginationMode="server"
                paginationModel={paginationModel}
                onPaginationModelChange={setPaginationModel}
                sortingMode="server"
                sortModel={sortModel}
                onSortModelChange={(model) => { setSortModel(model); setPaginationModel(m => ({ ...m, page: 0 })) }}
                loading={loading}
              />
            </Box>
          </Box>
        </Box>
      ) : (
        <ListPageShell filters={filterNode} actions={actions}>
          <DataTable
            rows={clients}
            columns={columns}
            rowCount={total}
            paginationMode="server"
            paginationModel={paginationModel}
            onPaginationModelChange={setPaginationModel}
            sortingMode="server"
            sortModel={sortModel}
            onSortModelChange={(model) => { setSortModel(model); setPaginationModel(m => ({ ...m, page: 0 })) }}
            loading={loading}
          />
        </ListPageShell>
      )}

      <Modal
        open={modalOpen}
        title={editingClient ? t('project.client.dialog.edit') : t('project.client.dialog.add')}
        width={800}
        onCancel={() => setModalOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setModalOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" onClick={() => form.submit()} disabled={createMutation.isPending || updateMutation.isPending}>
            {editingClient ? t('project.client.dialog.update') : t('common.action.create')}
          </Button>,
        ]}
      >
        <Form form={form} layout="vertical" onFinish={handleSubmit} initialValues={EMPTY_CLIENT_FORM}>
          <Box sx={FORM_GRID}>
            <Form.Item
              name="name"
              label={t('project.client.field.name')}
              style={NO_ITEM_MARGIN}
              rules={[{ required: true, message: t('project.client.toast.nameRequired') }]}
            >
              <Input />
            </Form.Item>
            <Form.Item name="short_name" label={t('project.client.field.shortName')} style={NO_ITEM_MARGIN}>
              <Input />
            </Form.Item>
            <Form.Item name="industry" label={t('project.client.field.industry')} style={NO_ITEM_MARGIN}>
              <Input />
            </Form.Item>
            <Form.Item name="contact_person" label={t('project.client.field.contact')} style={NO_ITEM_MARGIN}>
              <Input />
            </Form.Item>
            <Form.Item name="contact_email" label={t('project.client.field.email')} style={NO_ITEM_MARGIN}>
              <Input type="email" />
            </Form.Item>
            <Form.Item name="contact_phone" label={t('project.client.field.phone')} style={NO_ITEM_MARGIN}>
              <Input />
            </Form.Item>
            <Box sx={FORM_WIDE}>
              <Form.Item name="address" label={t('project.client.field.address')} style={NO_ITEM_MARGIN}>
                <Input />
              </Form.Item>
            </Box>
            <Box sx={FORM_WIDE}>
              <Form.Item name="notes" label={t('project.client.field.notes')} style={NO_ITEM_MARGIN}>
                <Input.TextArea autoSize={{ minRows: 2 }} />
              </Form.Item>
            </Box>
          </Box>
        </Form>
      </Modal>

      <ConfirmDialog
        open={!!deleteConfirm}
        title={t('project.client.dialog.delete')}
        message={t('project.client.dialog.confirmDelete', { name: deleteConfirm?.name })}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)}
        confirmColor="error"
        confirmText={t('common.action.delete')}
        loading={deleteMutation.isPending}
      />

      <ImportDialog<ImportClientRow, ImportClientResultRow>
        open={importOpen}
        onClose={() => setImportOpen(false)}
        title={t('project.client.import.title')}
        hint={t('project.client.import.hint')}
        fileName={importFileName}
        onSelectFile={handleImportFile}
        rows={importRows}
        previewColumns={[
          { header: t('project.client.column.name'), render: (row) => row.name },
          { header: t('project.client.column.shortName'), render: (row) => row.short_name || '-' },
          { header: t('project.client.column.contact'), render: (row) => row.contact_person || '-' },
        ]}
        overwrite={importOverwrite}
        onOverwriteChange={setImportOverwrite}
        overwriteLabel={t('importDialog.overwrite')}
        result={importResult}
        resultColumns={[{ header: t('project.client.column.name'), render: (r) => r.name }]}
        loading={importLoading}
        onSubmit={handleImportSubmit}
        sampleFileName="clients_sample.xlsx"
        sampleColumns={[
          { key: 'name', zh: '名称', en: 'Name' },
          { key: 'short_name', zh: '简称', en: 'Short Name' },
          { key: 'industry', zh: '行业', en: 'Industry' },
          { key: 'contact_person', zh: '联系人', en: 'Contact Person' },
          { key: 'contact_email', zh: '邮箱', en: 'Email' },
          { key: 'contact_phone', zh: '电话', en: 'Phone' },
          { key: 'address', zh: '地址', en: 'Address' },
          { key: 'notes', zh: '备注', en: 'Notes' },
        ]}
        sampleExampleRow={['示例客户有限公司', '示例客户', '互联网', '张三', 'zhangsan@example.com', '13800000000', '北京市朝阳区', '']}
      />
    </>
  )
}
