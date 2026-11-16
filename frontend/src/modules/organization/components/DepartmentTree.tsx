import { useState } from 'react'
import { Box, Text } from '@/ui'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import {
  DndContext,
  DragOverlay,
  PointerSensor,
  pointerWithin,
  useSensor,
  useSensors,
  type DragEndEvent,
  type DragMoveEvent,
  type DragStartEvent,
} from '@dnd-kit/core'
import { departmentApi, type Department } from '../api'
import { changesParent, descendantIds, findDepartment, resolveMove, zoneFor, type DropZone, type MoveTarget } from '../deptTree'
import { DepartmentTreeRow } from './DepartmentTreeRow'
import { ConfirmDialog, useToast } from '@/components'
import { apiErrorMessage } from '@/utils/apiError'

interface DepartmentTreeProps {
  departments: Department[]
  selectedId?: number
  canEdit: boolean
  onSelect: (id: number) => void
  onAdd: (parentId: number) => void
  onEdit: (dept: Department) => void
  onDelete: (dept: Department) => void
}

// The shadow MUI's `boxShadow: 3` drew under the name while it is dragged; `@/ui` takes a CSS value only.
const DRAG_SHADOW = '0 3px 5px -1px rgba(0, 0, 0, 0.2), 0 6px 10px 0 rgba(0, 0, 0, 0.14), 0 1px 18px 0 rgba(0, 0, 0, 0.12)'

// The organization as a tree. Choosing a department selects it; with the edit right a department can also be dragged:
// the order among its siblings changes at once, a new parent is asked about first.
export function DepartmentTree({ departments, selectedId, canEdit, onSelect, onAdd, onEdit, onDelete }: DepartmentTreeProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [collapsed, setCollapsed] = useState<Set<number>>(new Set())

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

  const toggle = (id: number) =>
    setCollapsed((prev) => {
      const next = new Set(prev)
      if (!next.delete(id)) next.add(id)
      return next
    })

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
    const target = resolveMove(departments, id, Number(e.over.id), zoneFor(pointerY(e), e.over.rect.top, e.over.rect.height))
    if (!target) return
    if (changesParent(departments, id, target)) setPendingMove({ id, target })
    else moveMutation.mutate({ id, target })
  }

  // What cannot be dropped on while dragging: the department itself and everything below it.
  const blocked = activeId === null ? null : new Set([activeId, ...descendantIds(departments, activeId)])

  if (departments.length === 0) {
    return <Text variant="body2" color="text.secondary" sx={{ p: 1 }}>{t('common.empty.noRecords')}</Text>
  }

  return (
    <Box>
      <DndContext
        sensors={sensors}
        collisionDetection={pointerWithin}
        onDragStart={handleDragStart}
        onDragMove={handleDragMove}
        onDragEnd={handleDragEnd}
        onDragCancel={stopDragging}
      >
        <Box role="tree" aria-label={t('org.deptList.title')}>
          {departments.map((dept) => (
            <DepartmentTreeRow
              key={dept.id}
              dept={dept}
              depth={0}
              selectedId={selectedId}
              collapsed={collapsed}
              canEdit={canEdit}
              blocked={blocked}
              hint={hint}
              dragHint={t('deptSettings.dragHint')}
              onToggle={toggle}
              onSelect={onSelect}
              onAdd={onAdd}
              onEdit={onEdit}
              onDelete={onDelete}
            />
          ))}
        </Box>
        {/* just the name, not a copy of the whole row; no flight back to the old place, as a drop may open a question */}
        <DragOverlay dropAnimation={null} style={{ width: 'max-content', height: 'auto' }}>
          {activeId !== null && (
            <Box sx={{ px: 1.5, py: 0.75, bgcolor: 'background.paper', border: '1px solid', borderColor: 'primary.main', borderRadius: 1, boxShadow: DRAG_SHADOW }}>
              <Text sx={{ fontSize: '0.85rem' }}>{findDepartment(departments, activeId)?.name}</Text>
            </Box>
          )}
        </DragOverlay>
      </DndContext>

      <ConfirmDialog
        open={!!pendingMove}
        title={t('deptSettings.move.title')}
        message={pendingMove
          ? t(pendingMove.target.parentId === null ? 'deptSettings.move.toTop' : 'deptSettings.move.confirm', {
              name: findDepartment(departments, pendingMove.id)?.name,
              target: pendingMove.target.parentId === null ? '' : findDepartment(departments, pendingMove.target.parentId)?.name,
            })
          : ''}
        loading={moveMutation.isPending}
        onConfirm={() => pendingMove && moveMutation.mutate(pendingMove)}
        onCancel={() => setPendingMove(null)}
      />
    </Box>
  )
}
