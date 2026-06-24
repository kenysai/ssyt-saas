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
  Paper,
  IconButton,
  Chip,
} from '@mui/material'
import { Add as AddIcon, Edit as EditIcon, Delete as DeleteIcon, DragIndicator as DragIndicatorIcon } from '@mui/icons-material'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { departmentApi, type Department, type CreateDepartmentRequest, type ReorderItem } from '../api'
import { employeeApi } from '@/modules/employee/api'
import { useToast, ConfirmDialog } from '@/components'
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
      toast.success('部门创建成功')
      queryClient.invalidateQueries({ queryKey: ['departments'] })
      setModalOpen(false)
      resetForm()
    },
    onError: () => toast.error('部门创建失败'),
  })

  const updateMutation = useMutation({
    mutationFn: (data: { id: number; data: Partial<Department> }) => departmentApi.update(data.id, data.data),
    onSuccess: () => {
      toast.success('部门更新成功')
      queryClient.invalidateQueries({ queryKey: ['departments'] })
      setModalOpen(false)
      setEditingDept(null)
      resetForm()
    },
    onError: () => toast.error('部门更新失败'),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => departmentApi.delete(id),
    onSuccess: () => {
      toast.success('部门删除成功')
      queryClient.invalidateQueries({ queryKey: ['departments'] })
      setDeleteConfirm(null)
    },
    onError: () => toast.error('部门删除失败'),
  })

  const reorderMutation = useMutation({
    mutationFn: (items: ReorderItem[]) => departmentApi.reorder(items),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['departments'] })
    },
    onError: () => toast.error('排序更新失败'),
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
      toast.error('请输入部门名称')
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

      // 找到这两个部门
      const activeDept = findDepartmentById(treeDepartments, activeId)
      const overDept = findDepartmentById(treeDepartments, overId)

      if (!activeDept || !overDept) return

      // 只允许在同一父节点下拖拽
      const activeParentId = activeDept.parent_id
      const overParentId = overDept.parent_id

      if (activeParentId !== overParentId) {
        toast.warning('只能在同一层级内调整顺序')
        return
      }

      // 找到同一父节点下的所有兄弟节点
      const siblings = findSiblingsByParentId(treeDepartments, activeParentId)

      // 找到 active 和 over 在 siblings 中的索引
      const activeIndex = siblings.findIndex((d) => d.id === activeId)
      const overIndex = siblings.findIndex((d) => d.id === overId)

      if (activeIndex === -1 || overIndex === -1) return

      // 使用 arrayMove 计算新顺序
      const newOrder = arrayMove(siblings, activeIndex, overIndex)

      // 构建 reorder items
      const reorderItems: ReorderItem[] = newOrder.map((dept, index) => ({
        id: dept.id,
        sort_order: index,
      }))

      // 调用 reorder API
      reorderMutation.mutate(reorderItems)
    }
  }

  // 辅助函数：根据 ID 找部门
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

  // 辅助函数：根据 parent_id 找兄弟节点
  const findSiblingsByParentId = (depts: Department[], parentId: number | undefined): Department[] => {
    if (parentId === undefined) {
      // 根节点
      return depts
    }
    const parent = findDepartmentById(depts, parentId)
    return parent?.children || []
  }

  const employees = employeeData?.success ? employeeData.data.items : []
  const treeDepartments = treeData?.success ? treeData.data.departments : []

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
          部门管理
        </Typography>
        <Button variant="contained" startIcon={<AddIcon />} onClick={() => handleOpenModal()}>
          添加根部门
        </Button>
      </Box>

      <Paper variant="outlined" sx={{ p: 2 }}>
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
                onAdd={handleOpenModal}
                onEdit={handleOpenModal}
                onDelete={setDeleteConfirm}
              />
            ))}
          </SortableContext>
        </DndContext>
      </Paper>

      {/* Add/Edit Dialog */}
      <Dialog open={modalOpen} onClose={() => setModalOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{editingDept ? '编辑部门' : '添加部门'}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <TextField
              label="名称"
              required
              value={formData.name}
              onChange={(e) => setFormData({ ...formData, name: e.target.value })}
              fullWidth
            />
            <FormControl fullWidth>
              <InputLabel>负责人</InputLabel>
              <Select
                value={formData.leader_id}
                label="负责人"
                onChange={(e) => setFormData({ ...formData, leader_id: e.target.value })}
              >
                <MenuItem value="">无</MenuItem>
                {employees.map((emp) => (
                  <MenuItem key={emp.id} value={String(emp.id)}>
                    {emp.name} ({emp.employee_no})
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
            <FormControlLabel
              control={<Switch checked={formData.hide_dept} onChange={(e) => setFormData({ ...formData, hide_dept: e.target.checked })} />}
              label="隐藏部门"
            />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setModalOpen(false)}>取消</Button>
          <Button variant="contained" onClick={handleSubmit} disabled={createMutation.isPending || updateMutation.isPending}>
            {editingDept ? '更新' : '创建'}
          </Button>
        </DialogActions>
      </Dialog>

      {/* Delete Confirm Dialog */}
      <ConfirmDialog
        open={!!deleteConfirm}
        title="删除部门"
        message={`确定要删除 "${deleteConfirm?.name}" 吗？`}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)}
        confirmColor="error"
        confirmText="删除"
        loading={deleteMutation.isPending}
      />
    </Box>
  )
}

// SortableTreeItem 组件
interface SortableTreeItemProps {
  dept: Department
  depth: number
  onAdd: (dept?: Department, parentId?: number) => void
  onEdit: (dept: Department) => void
  onDelete: (dept: Department) => void
}

function SortableTreeItem({ dept, depth, onAdd, onEdit, onDelete }: SortableTreeItemProps) {
  const {
    attributes,
    listeners,
    setNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: String(dept.id) })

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
        {/* 拖拽手柄 */}
        <IconButton
          {...attributes}
          {...listeners}
          size="small"
          sx={{ cursor: 'grab', mr: 0.5 }}
        >
          <DragIndicatorIcon fontSize="small" color="action" />
        </IconButton>

        {/* 部门信息 */}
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
          <Chip label="隐藏" size="small" color="default" variant="outlined" />
        )}

        {/* 操作按钮 */}
        <Box sx={{ ml: 'auto', display: 'flex', gap: 0.5 }}>
          <IconButton size="small" onClick={() => onAdd(undefined, dept.id)} title="添加子部门">
            <AddIcon fontSize="small" />
          </IconButton>
          <IconButton size="small" onClick={() => onEdit(dept)} title="编辑">
            <EditIcon fontSize="small" />
          </IconButton>
          <IconButton size="small" color="error" onClick={() => onDelete(dept)} title="删除">
            <DeleteIcon fontSize="small" />
          </IconButton>
        </Box>
      </Box>

      {/* 子节点 */}
      {dept.children && dept.children.length > 0 && (
        <SortableContext items={childIds} strategy={verticalListSortingStrategy}>
          {dept.children.map((child) => (
            <SortableTreeItem
              key={child.id}
              dept={child}
              depth={depth + 1}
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