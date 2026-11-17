import { useState } from 'react'
import { Button, Dropdown } from 'antd'
import {
  AddIcon,
  ChevronRightIcon,
  DeleteIcon,
  DragIndicatorIcon,
  EditIcon,
  ExpandMoreIcon,
  HiddenIcon,
  ICON_SIZE,
  MoreVertIcon,
} from '@/ui/icons'
import { useDraggable, useDroppable } from '@dnd-kit/core'
import { useTranslation } from 'react-i18next'
import { Box, Text } from '@/ui'
import palette from '@/theme/palette'
import type { Department } from '../api'
import { subtreeCount, type DropZone } from '../deptTree'

interface DepartmentTreeRowProps {
  dept: Department
  depth: number
  selectedId?: number
  collapsed: Set<number>
  canEdit: boolean
  blocked: Set<number> | null // while dragging: rows that cannot take the dragged department
  hint: { overId: number; zone: DropZone } | null
  dragHint: string // what the handle says when pointed at
  onToggle: (id: number) => void
  onSelect: (id: number) => void
  onAdd: (parentId: number) => void
  onEdit: (dept: Department) => void
  onDelete: (dept: Department) => void
}

// The neutral fill of the MUI palette's `action.selected`, which the app's palette has no entry for.
const SELECTED = 'rgba(0, 0, 0, 0.08)'

// One department in the tree: pick it to see its people on the right. With the edit right its row can be picked up by
// the handle and dropped on any other row (the top quarter puts it in front, the bottom quarter behind, the middle
// inside: see deptTree.ts), and the buttons that add a sub-department, edit and delete appear under the pointer.
export function DepartmentTreeRow(props: DepartmentTreeRowProps) {
  const { dept, depth, selectedId, collapsed, canEdit, blocked, hint, dragHint, onToggle, onSelect, onAdd, onEdit, onDelete } = props
  const { t } = useTranslation()
  const { attributes, listeners, setNodeRef: setDragRef, setActivatorNodeRef, isDragging } = useDraggable({ id: String(dept.id), disabled: !canEdit })
  const { setNodeRef: setDropRef } = useDroppable({ id: String(dept.id), disabled: !!blocked?.has(dept.id) })
  const zone = hint?.overId === dept.id ? hint.zone : null
  const selected = dept.id === selectedId
  const hasChildren = !!dept.children?.length
  const open = !collapsed.has(dept.id)
  const [menuOpen, setMenuOpen] = useState(false)
  const stop = (e: React.SyntheticEvent) => e.stopPropagation()

  return (
    <Box>
      <Box
        ref={(el: HTMLElement | null) => {
          setDragRef(el)
          setDropRef(el)
        }}
        data-testid={`dept-row-${dept.id}`}
        role="treeitem"
        aria-level={depth + 1}
        aria-selected={selected}
        aria-expanded={hasChildren ? open : undefined}
        tabIndex={0}
        onClick={() => onSelect(dept.id)}
        onKeyDown={(e) => {
          if (e.target === e.currentTarget && (e.key === 'Enter' || e.key === ' ')) {
            e.preventDefault()
            onSelect(dept.id)
          }
        }}
        sx={{
          display: 'flex',
          alignItems: 'center',
          gap: 0.5,
          minHeight: 34,
          pl: 0.5,
          pr: 0.75,
          ml: `${depth * 16}px`,
          borderRadius: '8px',
          cursor: 'pointer',
          bgcolor: zone === 'inside' ? SELECTED : selected ? 'primary.light' : 'transparent',
          outline: zone === 'inside' ? '1px solid' : 'none',
          outlineColor: 'primary.main',
          opacity: isDragging ? 0.4 : 1,
          // the line shows where it would go; a shadow, so that nothing shifts while dragging
          boxShadow: zone === 'before'
            ? `0 -3px 0 0 ${palette.primary.main}`
            : zone === 'after' ? `0 3px 0 0 ${palette.primary.main}` : 'none',
          '&:hover': { bgcolor: selected ? 'primary.light' : 'grey.50' },
          '&:focus-visible': { outline: '2px solid', outlineColor: 'primary.main' },
          // the grip and the buttons stay in the layout and fade in, so nothing shifts when the pointer arrives
          '& .dept-row-handle': { opacity: isDragging ? 1 : 0, transition: 'opacity 120ms' },
          '&:hover .dept-row-actions, &:focus-within .dept-row-actions, &:hover .dept-row-handle, &:focus-within .dept-row-handle': { opacity: 1 },
          ...(selected || menuOpen ? { '& .dept-row-actions': { opacity: 1 } } : {}),
        }}
      >
        <Box sx={{ width: 20, display: 'flex', justifyContent: 'center', flexShrink: 0 }}>
          {hasChildren && (
            <Button
              size="small"
              type="text"
              style={{ padding: 0, width: 20, height: 20 }}
              onClick={(e) => { stop(e); onToggle(dept.id) }}
              icon={open ? <ExpandMoreIcon aria-hidden style={{ fontSize: ICON_SIZE.lg }} /> : <ChevronRightIcon aria-hidden style={{ fontSize: ICON_SIZE.lg }} />}
              aria-label={t(open ? 'org.tree.collapse' : 'org.tree.expand', { name: dept.name })}
            />
          )}
        </Box>

        {canEdit && (
          <Button
            ref={setActivatorNodeRef}
            className="dept-row-handle"
            {...attributes}
            {...listeners}
            size="small"
            type="text"
            onClick={stop}
            style={{ padding: 2, height: 20, cursor: 'grab', touchAction: 'none', color: palette.text.disabled }}
            icon={<DragIndicatorIcon aria-hidden style={{ fontSize: ICON_SIZE.lg }} />}
            aria-label={t('deptSettings.action.drag', { name: dept.name })}
            title={dragHint}
          />
        )}

        <Text noWrap sx={{ flex: 1, minWidth: 0, fontSize: '0.875rem', fontWeight: selected ? 600 : depth === 0 ? 500 : 400 }}>
          {dept.name}
        </Text>
        {dept.hide_dept && <HiddenIcon aria-hidden style={{ fontSize: ICON_SIZE.md, color: palette.text.disabled }} title={t('deptSettings.hidden')} />}
        <Text variant="caption" color="text.secondary" sx={{ minWidth: 20, textAlign: 'right' }}>
          {subtreeCount(dept)}
        </Text>

        {canEdit && (
          <Box className="dept-row-actions" sx={{ display: 'flex', opacity: 0, transition: 'opacity 120ms' }} onClick={stop}>
            <Dropdown
              trigger={['click']}
              open={menuOpen}
              onOpenChange={setMenuOpen}
              menu={{
                items: [
                  { key: 'add', icon: <AddIcon aria-hidden />, label: t('deptSettings.action.addChild') },
                  { key: 'edit', icon: <EditIcon aria-hidden />, label: t('common.action.edit') },
                  { key: 'delete', danger: true, icon: <DeleteIcon aria-hidden />, label: t('common.action.delete') },
                ],
                onClick: ({ key }) => {
                  setMenuOpen(false)
                  if (key === 'add') onAdd(dept.id)
                  else if (key === 'edit') onEdit(dept)
                  else onDelete(dept)
                },
              }}
            >
              <Button
                size="small"
                type="text"
                style={{ padding: 2 }}
                icon={<MoreVertIcon aria-hidden style={{ fontSize: ICON_SIZE.lg }} />}
                title={t('common.label.actions')}
                aria-label={`${t('common.label.actions')} ${dept.name}`}
                aria-haspopup="menu"
                aria-expanded={menuOpen || undefined}
              />
            </Dropdown>
          </Box>
        )}
      </Box>

      {hasChildren && open && dept.children!.map((child) => (
        <DepartmentTreeRow key={child.id} {...props} dept={child} depth={depth + 1} />
      ))}
    </Box>
  )
}
