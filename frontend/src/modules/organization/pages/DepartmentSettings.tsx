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
} from '@mui/material'
import { Add as AddIcon, Edit as EditIcon, Delete as DeleteIcon, DragIndicator as DragIndicatorIcon, Upload as UploadIcon } from '@mui/icons-material'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { departmentApi, type Department, type CreateDepartmentRequest, type ReorderItem, type ImportDepartmentRow, type ImportDepartmentResult, type ImportDepartmentResultRow } from '../api'
import { employeeApi } from '@/modules/employee/api'
import { useToast, ConfirmDialog, ImportDialog } from '@/components'
import { parseTableFile, cleanText } from '@/utils/importFile'
import { useAuthStore } from '@/store/authStore'
import {
  DndContext,
  closestCenter,
  KeyboardSensor,
  PointerSensor,
  useSensor,
  useSensors,
  DragEndEvent,
} from '@dnd-kit/core'
import {
  arrayMove,
  SortableContext,
  sortableKeyboardCoordinates,
  verticalListSortingStrategy,
  useSortable,
} from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'

export function DepartmentSettings() {
  const { t } = useTranslation()
  const [modalOpen, setModalOpen] = useState(false)
  const [editingDept, setEditingDept] = useState<Department | null>(null)
  const [selectedParentId, setSelectedParentId] = useState<number | undefined>()
  const [deleteConfirm, setDeleteConfirm] = useState<Department | null>(null)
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
    onError: () => toast.error(t('deptSettings.toast.createFailed')),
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
    onError: () => toast.error(t('deptSettings.toast.updateFailed')),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => departmentApi.delete(id),
    onSuccess: () => {
      toast.success(t('deptSettings.toast.deleteSuccess'))
      queryClient.invalidateQueries({ queryKey: ['departments'] })
      setDeleteConfirm(null)
    },
    onError: () => toast.error(t('deptSettings.toast.deleteFailed')),
  })

  const reorderMutation = useMutation({
    mutationFn: (items: ReorderItem[]) => departmentApi.reorder(items),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['departments'] })
    },
    onError: () => toast.error(t('deptSettings.toast.reorderFailed')),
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

  const sensors = useSensors(
    useSensor(PointerSensor),
    useSensor(KeyboardSensor, {
      coordinateGetter: sortableKeyboardCoordinates,
    })
  )

  const handleDragEnd = (event: DragEndEvent) => {
    const { active, over } = event

    if (over && active.id !== over.id) {
      const activeId = Number(active.id)
      const overId = Number(over.id)

      const activeDept = findDepartmentById(treeDepartments, activeId)
      const overDept = findDepartmentById(treeDepartments, overId)

      if (!activeDept || !overDept) return

      const activeParentId = activeDept.parent_id
      const overParentId = overDept.parent_id

      if (activeParentId !== overParentId) {
        toast.warning(t('deptSettings.toast.sameLevelOnly'))
        return
      }

      const siblings = findSiblingsByParentId(treeDepartments, activeParentId)

      const activeIndex = siblings.findIndex((d) => d.id === activeId)
      const overIndex = siblings.findIndex((d) => d.id === overId)

      if (activeIndex === -1 || overIndex === -1) return

      const newOrder = arrayMove(siblings, activeIndex, overIndex)

      const reorderItems: ReorderItem[] = newOrder.map((dept, index) => ({
        id: dept.id,
        sort_order: index,
      }))

      reorderMutation.mutate(reorderItems)
    }
  }

  const findDepartmentById = (depts: Department[], id: number): Department | null => {
    for (const dept of depts) {
      if (dept.id === id) return dept
      if (dept.children) {
        const found = findDepartmentById(dept.children, id)
        if (found) return found
      }
    }
    return null
  }

  const findSiblingsByParentId = (depts: Department[], parentId: number | undefined): Department[] => {
    if (parentId === undefined) {
      return depts
    }
    const parent = findDepartmentById(depts, parentId)
    return parent?.children || []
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
    } catch {
      toast.error(t('importDialog.toast.requestFailed'))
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

  const rootIds = treeDepartments.map((d) => String(d.id))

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
        <DndContext
          sensors={sensors}
          collisionDetection={closestCenter}
          onDragEnd={handleDragEnd}
        >
          <SortableContext items={rootIds} strategy={verticalListSortingStrategy}>
            {treeDepartments.map((dept) => (
              <SortableTreeItem
                key={dept.id}
                dept={dept}
                depth={0}
                canEdit={canEdit}
                onAdd={handleOpenModal}
                onEdit={handleOpenModal}
                onDelete={setDeleteConfirm}
              />
            ))}
          </SortableContext>
        </DndContext>
      </Box>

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

      {/* Delete Confirm Dialog */}
      <ConfirmDialog
        open={!!deleteConfirm}
        title={t('deptSettings.delete.title')}
        message={t('deptSettings.delete.confirm', { name: deleteConfirm?.name })}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)}
        confirmColor="error"
        confirmText={t('common.action.delete')}
        loading={deleteMutation.isPending}
      />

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

// SortableTreeItem component
interface SortableTreeItemProps {
  dept: Department
  depth: number
  canEdit: boolean
  onAdd: (dept?: Department, parentId?: number) => void
  onEdit: (dept: Department) => void
  onDelete: (dept: Department) => void
}

function SortableTreeItem({ dept, depth, canEdit, onAdd, onEdit, onDelete }: SortableTreeItemProps) {
  const { t } = useTranslation()
  const {
    attributes,
    listeners,
    setNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: String(dept.id), disabled: !canEdit })

  const style = {
    transform: CSS.Transform.toString(transform),
    transition,
    opacity: isDragging ? 0.5 : 1,
  }

  const childIds = dept.children?.map((d) => String(d.id)) || []

  return (
    <Box ref={setNodeRef} style={style}>
      <Box
        sx={{
          display: 'flex',
          alignItems: 'center',
          gap: 0.5,
          py: 0.75,
          pl: 1,
          pr: 1.5,
          ml: depth * 12,
          bgcolor: depth === 0 ? 'background.paper' : 'action.hover',
          borderRadius: 1,
          border: '1px solid',
          borderColor: 'divider',
          mb: 0.5,
          '&:hover': {
            bgcolor: depth === 0 ? 'action.hover' : 'action.selected',
          },
        }}
      >
        {canEdit && (
          <IconButton
            {...attributes}
            {...listeners}
            size="small"
            sx={{ cursor: 'grab', mr: 0.5 }}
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

      {dept.children && dept.children.length > 0 && (
        <SortableContext items={childIds} strategy={verticalListSortingStrategy}>
          {dept.children.map((child) => (
            <SortableTreeItem
              key={child.id}
              dept={child}
              depth={depth + 1}
              canEdit={canEdit}
              onAdd={onAdd}
              onEdit={onEdit}
              onDelete={onDelete}
            />
          ))}
        </SortableContext>
      )}
    </Box>
  )
}
