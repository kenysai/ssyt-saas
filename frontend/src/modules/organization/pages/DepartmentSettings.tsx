import { useState } from 'react'
import {
  Box,
  Button,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  TextField,
  FormControl,
  InputLabel,
  Select,
  MenuItem,
  FormControlLabel,
  Switch,
  CircularProgress,
  Typography,
  IconButton,
  Chip,
  Alert,
  Autocomplete,
} from '@mui/material'
import { Add as AddIcon, Edit as EditIcon, Delete as DeleteIcon, DragIndicator as DragIndicatorIcon, Upload as UploadIcon } from '@mui/icons-material'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { departmentApi, type Department, type CreateDepartmentRequest, type ImportDepartmentRow, type ImportDepartmentResult, type ImportDepartmentResultRow } from '../api'
import { employeeApi } from '@/modules/employee/api'
import { useToast, ConfirmDialog, ImportDialog } from '@/components'
import { apiErrorMessage } from '@/utils/apiError'
import { parseTableFile, cleanText } from '@/utils/importFile'
import { useAuthStore } from '@/store/authStore'
import {
  DndContext,
  DragOverlay,
  PointerSensor,
  pointerWithin,
  useDraggable,
  useDroppable,
  useSensor,
  useSensors,
  type DragEndEvent,
  type DragMoveEvent,
  type DragStartEvent,
} from '@dnd-kit/core'
import { changesParent, descendantIds, findDepartment, flattenWithPath, resolveMove, zoneFor, type DropZone, type MoveTarget } from '../deptTree'

export function DepartmentSettings() {
  const { t } = useTranslation()
  const [modalOpen, setModalOpen] = useState(false)
  const [editingDept, setEditingDept] = useState<Department | null>(null)
  const [selectedParentId, setSelectedParentId] = useState<number | undefined>()
  const [deleteConfirm, setDeleteConfirm] = useState<Department | null>(null)
  const [moveTo, setMoveTo] = useState<{ id: number; path: string } | null>(null) // where the people of a deleted department go
  const [formData, setFormData] = useState({
    name: '',
    leader_id: '',
    hide_dept: false,
  })
  const toast = useToast()
  const queryClient = useQueryClient()
  const canEdit = useAuthStore((s) => s.hasPermission('department:edit'))

  const { data: treeData, isLoading } = useQuery({
    queryKey: ['departments', 'tree'],
    queryFn: departmentApi.tree,
  })

  const { data: employeeData } = useQuery({
    queryKey: ['employees', 'for-leader'],
    queryFn: () => employeeApi.list({ status: 'active', page_size: 1000 }),
  })

  const createMutation = useMutation({
    mutationFn: (data: CreateDepartmentRequest) => departmentApi.create(data),
    onSuccess: () => {
      toast.success(t('deptSettings.toast.createSuccess'))
      queryClient.invalidateQueries({ queryKey: ['departments'] })
      setModalOpen(false)
      resetForm()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('deptSettings.toast.createFailed'))),
  })

  const updateMutation = useMutation({
    mutationFn: (data: { id: number; data: Partial<Department> }) => departmentApi.update(data.id, data.data),
    onSuccess: () => {
      toast.success(t('deptSettings.toast.updateSuccess'))
      queryClient.invalidateQueries({ queryKey: ['departments'] })
      setModalOpen(false)
      setEditingDept(null)
      resetForm()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('deptSettings.toast.updateFailed'))),
  })

  // What is still in the department being deleted decides what the dialog asks.
  const { data: usageData, isLoading: usageLoading } = useQuery({
    queryKey: ['departments', 'usage', deleteConfirm?.id],
    queryFn: () => departmentApi.usage(deleteConfirm!.id),
    enabled: !!deleteConfirm,
    gcTime: 0,
  })
  const usage = usageData?.success ? usageData.data : null

  const closeDelete = () => {
    setDeleteConfirm(null)
    setMoveTo(null)
  }

  const deleteMutation = useMutation({
    mutationFn: ({ id, to }: { id: number; to?: number }) => departmentApi.delete(id, to),
    onSuccess: () => {
      toast.success(t('deptSettings.toast.deleteSuccess'))
      queryClient.invalidateQueries({ queryKey: ['departments'] })
      queryClient.invalidateQueries({ queryKey: ['employees'] })
      closeDelete()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('deptSettings.toast.deleteFailed'))),
  })

  // Dragging: which department is held, where the pointer would drop it, and a move to a new parent waiting for
  // the user's confirmation (changing the order among siblings needs none).
  const [activeId, setActiveId] = useState<number | null>(null)
  const [hint, setHint] = useState<{ overId: number; zone: DropZone } | null>(null)
  const [pendingMove, setPendingMove] = useState<{ id: number; target: MoveTarget } | null>(null)

  const moveMutation = useMutation({
    mutationFn: ({ id, target }: { id: number; target: MoveTarget }) =>
      departmentApi.move(id, { parent_id: target.parentId, index: target.index }),
    onSuccess: () => {
      toast.success(t('deptSettings.toast.moveSuccess'))
      queryClient.invalidateQueries({ queryKey: ['departments'] })
      setPendingMove(null)
    },
    onError: (e: unknown) => {
      toast.error(apiErrorMessage(e, t('deptSettings.toast.moveFailed')))
      setPendingMove(null)
    },
  })

  const resetForm = () => {
    setFormData({ name: '', leader_id: '', hide_dept: false })
  }

  const handleOpenModal = (dept?: Department, parentId?: number) => {
    if (dept) {
      setEditingDept(dept)
      setSelectedParentId(undefined)
      setFormData({
        name: dept.name,
        leader_id: dept.leader_id ? String(dept.leader_id) : '',
        hide_dept: dept.hide_dept || false,
      })
    } else {
      setEditingDept(null)
      setSelectedParentId(parentId)
      resetForm()
    }
    setModalOpen(true)
  }

  const handleSubmit = () => {
    if (!formData.name) {
      toast.error(t('deptSettings.toast.nameRequired'))
      return
    }
    if (editingDept) {
      updateMutation.mutate({
        id: editingDept.id,
        data: {
          name: formData.name,
          leader_id: formData.leader_id ? Number(formData.leader_id) : undefined,
          hide_dept: formData.hide_dept,
        },
      })
    } else {
      createMutation.mutate({
        name: formData.name,
        parent_id: selectedParentId,
        leader_id: formData.leader_id ? Number(formData.leader_id) : undefined,
        hide_dept: formData.hide_dept,
      })
    }
  }

  // A small distance before a drag starts, so that clicking the buttons on a row is not taken for a drag.
  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 6 } }))

  const pointerY = (e: { activatorEvent: Event; delta: { y: number } }) => (e.activatorEvent as PointerEvent).clientY + e.delta.y

  const handleDragStart = (e: DragStartEvent) => setActiveId(Number(e.active.id))

  const handleDragMove = (e: DragMoveEvent) => {
    if (!e.over) {
      setHint(null)
      return
    }
    const overId = Number(e.over.id)
    const zone = zoneFor(pointerY(e), e.over.rect.top, e.over.rect.height)
    setHint((h) => (h && h.overId === overId && h.zone === zone ? h : { overId, zone }))
  }

  const stopDragging = () => {
    setActiveId(null)
    setHint(null)
  }

  const handleDragEnd = (e: DragEndEvent) => {
    stopDragging()
    if (!e.over) return
    const id = Number(e.active.id)
    const target = resolveMove(treeDepartments, id, Number(e.over.id), zoneFor(pointerY(e), e.over.rect.top, e.over.rect.height))
    if (!target) return
    if (changesParent(treeDepartments, id, target)) setPendingMove({ id, target })
    else moveMutation.mutate({ id, target })
  }

  const employees = employeeData?.success ? employeeData.data.items : []
  const treeDepartments = treeData?.success ? treeData.data.departments : []

  // Batch import
  const [importOpen, setImportOpen] = useState(false)
  const [importRows, setImportRows] = useState<ImportDepartmentRow[]>([])
  const [importFileName, setImportFileName] = useState('')
  const [importResult, setImportResult] = useState<ImportDepartmentResult | null>(null)
  const [importLoading, setImportLoading] = useState(false)
  const [importOverwrite, setImportOverwrite] = useState(false)

  const openImport = () => {
    setImportRows([]); setImportFileName(''); setImportResult(null); setImportOverwrite(false); setImportOpen(true)
  }

  const handleImportFile = async (file: File) => {
    setImportFileName(file.name)
    setImportResult(null)
    try {
      const { headers, rows: rawRows } = await parseTableFile(file)
      const nameIdx = headers.indexOf('name')
      const parentPathIdx = headers.indexOf('parent_path')
      const orderIdx = headers.indexOf('order_index')
      const hideIdx = headers.indexOf('hide_dept')
      if (!headers.length || !rawRows.length) { toast.error(t('importDialog.toast.emptyFile')); return }
      const rows: ImportDepartmentRow[] = rawRows
        .map((r) => {
          const row: ImportDepartmentRow = {
            name: cleanText(r[nameIdx] || ''),
            parent_path: parentPathIdx >= 0 ? cleanText(r[parentPathIdx] || '') : '',
          }
          if (orderIdx >= 0 && r[orderIdx]) row.order_index = Number(cleanText(r[orderIdx])) || undefined
          if (hideIdx >= 0 && r[hideIdx]) row.hide_dept = ['1', 'true', '是', 'yes'].includes(cleanText(r[hideIdx]).toLowerCase())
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
      const res = await departmentApi.import(importRows, importOverwrite)
      if (res.success && res.data) {
        setImportResult(res.data)
        queryClient.invalidateQueries({ queryKey: ['departments'] })
      } else {
        toast.error(t('importDialog.toast.failed'))
      }
    } catch (e) {
      toast.error(apiErrorMessage(e, t('importDialog.toast.requestFailed')))
    } finally {
      setImportLoading(false)
    }
  }

  if (isLoading) {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', alignItems: 'center', minHeight: 400 }}>
        <CircularProgress />
      </Box>
    )
  }

  // What cannot be dropped on while dragging: the department itself and everything below it.
  const blocked = activeId === null ? null : new Set([activeId, ...descendantIds(treeDepartments, activeId)])

  return (
    <Box>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
        <Typography variant="h6">
          {t('deptSettings.title')}
        </Typography>
        {canEdit && (
          <Box sx={{ display: 'flex', gap: 1 }}>
            <Button variant="outlined" startIcon={<UploadIcon />} onClick={openImport}>{t('deptSettings.action.import')}</Button>
            <Button variant="contained" startIcon={<AddIcon />} onClick={() => handleOpenModal()}>
              {t('deptSettings.addRoot')}
            </Button>
          </Box>
        )}
      </Box>

      <Box sx={{ p: 2 }}>
        {canEdit && (
          <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mb: 1 }}>
            {t('deptSettings.dragHint')}
          </Typography>
        )}
        <DndContext
          sensors={sensors}
          collisionDetection={pointerWithin}
          onDragStart={handleDragStart}
          onDragMove={handleDragMove}
          onDragEnd={handleDragEnd}
          onDragCancel={stopDragging}
        >
          {treeDepartments.map((dept) => (
            <DepartmentTreeItem
              key={dept.id}
              dept={dept}
              depth={0}
              canEdit={canEdit}
              blocked={blocked}
              hint={hint}
              onAdd={handleOpenModal}
              onEdit={handleOpenModal}
              onDelete={setDeleteConfirm}
            />
          ))}
          {/* just the name, not a copy of the whole row; no flight back to the old place, as a drop may open a question */}
          <DragOverlay dropAnimation={null} style={{ width: 'max-content', height: 'auto' }}>
            {activeId !== null && (
              <Box sx={{ px: 1.5, py: 0.75, bgcolor: 'background.paper', border: '1px solid', borderColor: 'primary.main', borderRadius: 1, boxShadow: 3 }}>
                <Typography sx={{ fontSize: '0.85rem' }}>{findDepartment(treeDepartments, activeId)?.name}</Typography>
              </Box>
            )}
          </DragOverlay>
        </DndContext>
      </Box>

      <ConfirmDialog
        open={!!pendingMove}
        title={t('deptSettings.move.title')}
        message={pendingMove
          ? t(pendingMove.target.parentId === null ? 'deptSettings.move.toTop' : 'deptSettings.move.confirm', {
              name: findDepartment(treeDepartments, pendingMove.id)?.name,
              target: pendingMove.target.parentId === null ? '' : findDepartment(treeDepartments, pendingMove.target.parentId)?.name,
            })
          : ''}
        loading={moveMutation.isPending}
        onConfirm={() => pendingMove && moveMutation.mutate(pendingMove)}
        onCancel={() => setPendingMove(null)}
      />

      {/* Add/Edit Dialog */}
      <Dialog open={modalOpen} onClose={() => setModalOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{editingDept ? t('deptSettings.dialog.edit') : t('deptSettings.dialog.add')}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <TextField
              label={t('deptSettings.field.name')}
              required
              value={formData.name}
              onChange={(e) => setFormData({ ...formData, name: e.target.value })}
              fullWidth
            />
            <FormControl fullWidth>
              <InputLabel>{t('deptSettings.field.leader')}</InputLabel>
              <Select
                value={formData.leader_id}
                label={t('deptSettings.field.leader')}
                onChange={(e) => setFormData({ ...formData, leader_id: e.target.value })}
              >
                <MenuItem value="">{t('common.label.none')}</MenuItem>
                {employees.map((emp) => (
                  <MenuItem key={emp.id} value={String(emp.id)}>
                    {emp.name} ({emp.employee_no})
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
            <FormControlLabel
              control={<Switch checked={formData.hide_dept} onChange={(e) => setFormData({ ...formData, hide_dept: e.target.checked })} />}
              label={t('deptSettings.field.hideDept')}
            />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setModalOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleSubmit} disabled={createMutation.isPending || updateMutation.isPending}>
            {editingDept ? t('common.action.update') : t('common.action.create')}
          </Button>
        </DialogActions>
      </Dialog>

      {/* Delete dialog: a department with people (or WeCom mappings) in it needs a department to hand them to */}
      <Dialog open={!!deleteConfirm} onClose={closeDelete} maxWidth="sm" fullWidth>
        <DialogTitle>{t('deptSettings.delete.title')}</DialogTitle>
        <DialogContent>
          {usageLoading || !usage ? (
            <Box sx={{ display: 'flex', justifyContent: 'center', py: 2 }}><CircularProgress size={24} /></Box>
          ) : usage.child_count > 0 ? (
            <Alert severity="warning">{t('deptSettings.delete.hasChildren', { name: deleteConfirm?.name })}</Alert>
          ) : usage.member_count > 0 || usage.mapping_count > 0 ? (
            <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
              <Alert severity="info">
                {t('deptSettings.delete.inUse', { name: deleteConfirm?.name, members: usage.member_count, mappings: usage.mapping_count })}
              </Alert>
              <Autocomplete
                options={flattenWithPath(treeDepartments).filter((d) => d.id !== deleteConfirm?.id)}
                value={moveTo ? { id: moveTo.id, name: '', path: moveTo.path } : null}
                onChange={(_, v) => setMoveTo(v ? { id: v.id, path: v.path } : null)}
                getOptionLabel={(d) => d.path}
                isOptionEqualToValue={(a, b) => a.id === b.id}
                renderInput={(params) => <TextField {...params} required autoFocus label={t('deptSettings.delete.moveTo')} />}
              />
            </Box>
          ) : (
            <Typography>{t('deptSettings.delete.confirm', { name: deleteConfirm?.name })}</Typography>
          )}
        </DialogContent>
        <DialogActions>
          <Button onClick={closeDelete}>{t('common.action.cancel')}</Button>
          <Button
            variant="contained"
            color="error"
            disabled={
              !usage || usage.child_count > 0 || deleteMutation.isPending ||
              ((usage.member_count > 0 || usage.mapping_count > 0) && !moveTo)
            }
            onClick={() => deleteConfirm && deleteMutation.mutate({ id: deleteConfirm.id, to: moveTo?.id })}
          >
            {usage && (usage.member_count > 0 || usage.mapping_count > 0) ? t('deptSettings.delete.confirmMove') : t('common.action.delete')}
          </Button>
        </DialogActions>
      </Dialog>

      <ImportDialog<ImportDepartmentRow, ImportDepartmentResultRow>
        open={importOpen}
        onClose={() => setImportOpen(false)}
        title={t('deptSettings.import.title')}
        hint={t('deptSettings.import.hint')}
        fileName={importFileName}
        onSelectFile={handleImportFile}
        rows={importRows}
        previewColumns={[
          { header: t('deptSettings.field.name'), render: (row) => row.name },
          { header: t('deptSettings.import.parentPath'), render: (row) => row.parent_path || '-' },
        ]}
        overwrite={importOverwrite}
        onOverwriteChange={setImportOverwrite}
        overwriteLabel={t('importDialog.overwrite')}
        result={importResult}
        resultColumns={[
          { header: t('deptSettings.field.name'), render: (r) => r.name },
          { header: t('deptSettings.import.parentPath'), render: (r) => r.path || '-' },
        ]}
        loading={importLoading}
        onSubmit={handleImportSubmit}
        sampleFileName="departments_sample.xlsx"
        sampleColumns={[
          { key: 'name', zh: '名称', en: 'Name' },
          { key: 'parent_path', zh: '上级部门路径', en: 'Parent Path' },
          { key: 'order_index', zh: '排序', en: 'Order' },
          { key: 'hide_dept', zh: '是否隐藏', en: 'Hidden' },
        ]}
        sampleExampleRow={['技术部', '', '1', '']}
      />
    </Box>
  )
}

// One department in the tree. Its row can be picked up by the handle and dropped on any other row: the top quarter
// of a row puts it in front, the bottom quarter behind, the middle inside (see deptTree.ts).
interface DepartmentTreeItemProps {
  dept: Department
  depth: number
  canEdit: boolean
  blocked: Set<number> | null // while dragging: rows that cannot take the dragged department
  hint: { overId: number; zone: DropZone } | null
  onAdd: (dept?: Department, parentId?: number) => void
  onEdit: (dept: Department) => void
  onDelete: (dept: Department) => void
}

function DepartmentTreeItem({ dept, depth, canEdit, blocked, hint, onAdd, onEdit, onDelete }: DepartmentTreeItemProps) {
  const { t } = useTranslation()
  const { attributes, listeners, setNodeRef: setDragRef, setActivatorNodeRef, isDragging } = useDraggable({ id: String(dept.id), disabled: !canEdit })
  const { setNodeRef: setDropRef } = useDroppable({ id: String(dept.id), disabled: !!blocked?.has(dept.id) })
  const zone = hint?.overId === dept.id ? hint.zone : null

  return (
    <Box>
      <Box
        ref={(el: HTMLElement | null) => {
          setDragRef(el)
          setDropRef(el)
        }}
        data-testid={`dept-row-${dept.id}`}
        sx={{
          display: 'flex',
          alignItems: 'center',
          gap: 0.5,
          py: 0.75,
          pl: 1,
          pr: 1.5,
          ml: depth * 12,
          bgcolor: zone === 'inside' ? 'action.selected' : depth === 0 ? 'background.paper' : 'action.hover',
          borderRadius: 1,
          border: '1px solid',
          borderColor: zone === 'inside' ? 'primary.main' : 'divider',
          mb: 0.5,
          opacity: isDragging ? 0.4 : 1,
          // the line shows where it would go; a shadow, so that nothing shifts while dragging
          boxShadow: (theme) =>
            zone === 'before' ? `0 -3px 0 0 ${theme.palette.primary.main}` : zone === 'after' ? `0 3px 0 0 ${theme.palette.primary.main}` : 'none',
          '&:hover': {
            bgcolor: depth === 0 ? 'action.hover' : 'action.selected',
          },
        }}
      >
        {canEdit && (
          <IconButton
            ref={setActivatorNodeRef}
            {...attributes}
            {...listeners}
            size="small"
            sx={{ cursor: 'grab', mr: 0.5, touchAction: 'none' }}
            aria-label={t('deptSettings.action.drag', { name: dept.name })}
          >
            <DragIndicatorIcon fontSize="small" color="action" />
          </IconButton>
        )}

        <Typography sx={{ fontWeight: depth === 0 ? 600 : 400, fontSize: depth === 0 ? '0.9rem' : '0.85rem' }}>
          {dept.name}
        </Typography>
        <Chip label={`ID: ${dept.id}`} size="small" variant="outlined" sx={{ ml: 0.5 }} />
        {dept.leader && (
          <Typography variant="caption" color="text.secondary" sx={{ ml: 1 }}>
            {dept.leader.name}
          </Typography>
        )}
        {dept.wecom_id && (
          <Chip label={`WX:${dept.wecom_id}`} size="small" color="primary" variant="outlined" />
        )}
        {dept.hide_dept && (
          <Chip label={t('deptSettings.hidden')} size="small" color="default" variant="outlined" />
        )}

        {canEdit && (
          <Box sx={{ ml: 'auto', display: 'flex', gap: 0.5 }}>
            <IconButton size="small" onClick={() => onAdd(undefined, dept.id)} title={t('deptSettings.action.addChild')}>
              <AddIcon fontSize="small" />
            </IconButton>
            <IconButton size="small" onClick={() => onEdit(dept)} title={t('common.action.edit')}>
              <EditIcon fontSize="small" />
            </IconButton>
            <IconButton size="small" color="error" onClick={() => onDelete(dept)} title={t('common.action.delete')}>
              <DeleteIcon fontSize="small" />
            </IconButton>
          </Box>
        )}
      </Box>

      {dept.children?.map((child) => (
        <DepartmentTreeItem
          key={child.id}
          dept={child}
          depth={depth + 1}
          canEdit={canEdit}
          blocked={blocked}
          hint={hint}
          onAdd={onAdd}
          onEdit={onEdit}
          onDelete={onDelete}
        />
      ))}
    </Box>
  )
}
