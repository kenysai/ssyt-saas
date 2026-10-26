import { useState } from 'react'
import { Box, IconButton, ListItemIcon, ListItemText, Menu, MenuItem, Typography } from '@mui/material'
import {
  Add as AddIcon,
  ChevronRight as ChevronRightIcon,
  Delete as DeleteIcon,
  DragIndicator as DragIndicatorIcon,
  Edit as EditIcon,
  ExpandMore as ExpandMoreIcon,
  MoreVert as MoreVertIcon,
  VisibilityOff as HiddenIcon,
} from '@mui/icons-material'
import { useDraggable, useDroppable } from '@dnd-kit/core'
import { useTranslation } from 'react-i18next'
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
  const [menuAnchor, setMenuAnchor] = useState<HTMLElement | null>(null)
  const menuOpen = Boolean(menuAnchor)
  const stop = (e: React.SyntheticEvent) => e.stopPropagation()
  const closeMenu = () => setMenuAnchor(null)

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
          bgcolor: zone === 'inside' ? 'action.selected' : selected ? 'primary.light' : 'transparent',
          outline: zone === 'inside' ? '1px solid' : 'none',
          outlineColor: 'primary.main',
          opacity: isDragging ? 0.4 : 1,
          // the line shows where it would go; a shadow, so that nothing shifts while dragging
          boxShadow: (theme) =>
            zone === 'before' ? `0 -3px 0 0 ${theme.palette.primary.main}` : zone === 'after' ? `0 3px 0 0 ${theme.palette.primary.main}` : 'none',
          '&:hover': { bgcolor: selected ? 'primary.light' : 'action.hover' },
          '&:focus-visible': { outline: '2px solid', outlineColor: 'primary.main' },
          '&:hover .dept-row-actions, &:focus-within .dept-row-actions': { opacity: 1 },
          ...(selected || menuOpen ? { '& .dept-row-actions': { opacity: 1 } } : {}),
        }}
      >
        <Box sx={{ width: 20, display: 'flex', justifyContent: 'center', flexShrink: 0 }}>
          {hasChildren && (
            <IconButton
              size="small"
              sx={{ p: 0 }}
              onClick={(e) => { stop(e); onToggle(dept.id) }}
              aria-label={t(open ? 'org.tree.collapse' : 'org.tree.expand', { name: dept.name })}
            >
              {open ? <ExpandMoreIcon sx={{ fontSize: 18 }} /> : <ChevronRightIcon sx={{ fontSize: 18 }} />}
            </IconButton>
          )}
        </Box>

        {canEdit && (
          <IconButton
            ref={setActivatorNodeRef}
            {...attributes}
            {...listeners}
            size="small"
            onClick={stop}
            sx={{ p: 0.25, cursor: 'grab', touchAction: 'none', color: 'text.disabled' }}
            aria-label={t('deptSettings.action.drag', { name: dept.name })}
            title={dragHint}
          >
            <DragIndicatorIcon sx={{ fontSize: 16 }} />
          </IconButton>
        )}

        <Typography noWrap sx={{ flex: 1, minWidth: 0, fontSize: '0.875rem', fontWeight: selected ? 600 : depth === 0 ? 500 : 400 }}>
          {dept.name}
        </Typography>
        {dept.hide_dept && <HiddenIcon sx={{ fontSize: 14, color: 'text.disabled' }} titleAccess={t('deptSettings.hidden')} />}
        <Typography variant="caption" color="text.secondary" sx={{ minWidth: 20, textAlign: 'right' }}>
          {subtreeCount(dept)}
        </Typography>

        {canEdit && (
          <Box className="dept-row-actions" sx={{ display: 'flex', opacity: 0, transition: 'opacity 120ms' }} onClick={stop}>
            <IconButton
              size="small"
              sx={{ p: 0.25 }}
              onClick={(e) => setMenuAnchor(e.currentTarget)}
              title={t('common.label.actions')}
              aria-label={`${t('common.label.actions')} ${dept.name}`}
              aria-haspopup="menu"
              aria-expanded={menuOpen ? 'true' : undefined}
            >
              <MoreVertIcon sx={{ fontSize: 16 }} />
            </IconButton>
            <Menu anchorEl={menuAnchor} open={menuOpen} onClose={closeMenu} onClick={stop}>
              <MenuItem onClick={() => { closeMenu(); onAdd(dept.id) }}>
                <ListItemIcon><AddIcon fontSize="small" /></ListItemIcon>
                <ListItemText>{t('deptSettings.action.addChild')}</ListItemText>
              </MenuItem>
              <MenuItem onClick={() => { closeMenu(); onEdit(dept) }}>
                <ListItemIcon><EditIcon fontSize="small" /></ListItemIcon>
                <ListItemText>{t('common.action.edit')}</ListItemText>
              </MenuItem>
              <MenuItem onClick={() => { closeMenu(); onDelete(dept) }} sx={{ color: 'error.main' }}>
                <ListItemIcon><DeleteIcon fontSize="small" color="error" /></ListItemIcon>
                <ListItemText>{t('common.action.delete')}</ListItemText>
              </MenuItem>
            </Menu>
          </Box>
        )}
      </Box>

      {hasChildren && open && dept.children!.map((child) => (
        <DepartmentTreeRow key={child.id} {...props} dept={child} depth={depth + 1} />
      ))}
    </Box>
  )
}
