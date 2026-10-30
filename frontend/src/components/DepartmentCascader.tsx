import { useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Box, Checkbox, Chip, FormControl, FormHelperText, IconButton, InputAdornment, InputLabel, List, ListItemButton, ListItemText, OutlinedInput, Popover, Typography } from '@mui/material'
import { ArrowDropDown as ArrowDropDownIcon, Check as CheckIcon, ChevronRight as ChevronRightIcon, Clear as ClearIcon } from '@mui/icons-material'
import type { Department } from '@/modules/organization/api'

interface DepartmentCascaderBaseProps {
  departments: Department[]
  label: string
  disabled?: boolean
  error?: boolean
  helperText?: string
  fullWidth?: boolean
  size?: 'small' | 'medium'
  minWidth?: number
}

interface DepartmentCascaderMultiProps extends DepartmentCascaderBaseProps {
  multiple?: true
  value: number[]
  onChange: (ids: number[]) => void
}

interface DepartmentCascaderSingleProps extends DepartmentCascaderBaseProps {
  multiple: false
  value: number | null
  onChange: (id: number | null) => void
  showUnassigned?: boolean
  unassignedLabel?: string
}

type DepartmentCascaderProps = DepartmentCascaderMultiProps | DepartmentCascaderSingleProps

// Cascading department picker: one column per tree level. `multiple` (default):
// clicking a row with children expands it, the checkbox selects it (any node can
// be selected, not only leaves) and the value shows as chips. `multiple={false}`:
// a single select without a radio dot — clicking a row selects it (and expands
// its children so the choice can be narrowed), a leaf closes the popover; the
// selected row gets a check mark, and the value can be cleared (empty = "all").
export function DepartmentCascader(props: DepartmentCascaderProps) {
  const { departments, label, disabled, error, helperText, fullWidth, size, minWidth } = props
  const { t } = useTranslation()
  const anchorRef = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)
  const [expanded, setExpanded] = useState<number[]>([]) // expanded node id per level

  // a single select may offer an "unassigned" row, and its label is the caller's to give
  const showUnassigned = props.multiple === false && !!props.showUnassigned
  const unassignedLabel = props.multiple === false ? props.unassignedLabel : undefined

  const pathMap = useMemo(() => {
    const map: Record<number, string> = {}
    const walk = (nodes: Department[], prefix: string) => {
      for (const n of nodes) {
        const p = prefix ? `${prefix} / ${n.name}` : n.name
        map[n.id] = p
        if (n.children?.length) walk(n.children, p)
      }
    }
    walk(departments, '')
    if (showUnassigned) {
      map[-1] = unassignedLabel || t('common.option.noData', { defaultValue: '无数据' })
    }
    return map
  }, [departments, showUnassigned, unassignedLabel, t])

  const nodeMap = useMemo(() => {
    const map: Record<number, Department> = {}
    const walk = (nodes: Department[]) => {
      for (const n of nodes) {
        map[n.id] = n
        if (n.children?.length) walk(n.children)
      }
    }
    walk(departments)
    return map
  }, [departments])

  const columns: Department[][] = [departments]
  for (const id of expanded) {
    const children = nodeMap[id]?.children
    if (!children?.length) break
    columns.push(children)
  }

  const isSelected = (id: number) => (props.multiple === false ? props.value === id : props.value.includes(id))

  const toggle = (id: number) => {
    if (props.multiple === false) return
    props.onChange(props.value.includes(id) ? props.value.filter((v) => v !== id) : [...props.value, id])
  }

  const expand = (level: number, node: Department) => {
    setExpanded((prev) => [...prev.slice(0, level), node.id])
  }

  const clickRow = (level: number, node: Department) => {
    const hasChildren = !!node.children?.length
    if (props.multiple === false) {
      props.onChange(node.id)
      if (hasChildren) expand(level, node)
      else setOpen(false)
      return
    }
    if (hasChildren) expand(level, node)
    else toggle(node.id)
  }

  const openPopover = () => {
    if (disabled) return
    setExpanded([])
    setOpen(true)
  }

  const single = props.multiple === false
  const hasValue = single ? props.value != null : props.value.length > 0
  // Chips always sit above the border in multi mode; in single mode the label floats like a Select's.
  const shrink = !single || hasValue || open
  const singleText = single && props.value != null ? pathMap[props.value] ?? '' : ''
  const controlSx = single && !fullWidth
    ? { width: minWidth ?? 130, minWidth: minWidth ?? 110 }
    : minWidth
      ? { minWidth }
      : undefined

  return (
    <FormControl fullWidth={fullWidth} error={error} disabled={disabled} size={size} sx={controlSx}>
      <InputLabel shrink={shrink}>{label}</InputLabel>
      <OutlinedInput
        ref={anchorRef}
        notched={shrink}
        label={label}
        readOnly
        title={singleText || undefined}
        onClick={openPopover}
        onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); openPopover() } }}
        inputProps={{ 'aria-haspopup': 'true', 'aria-expanded': open, style: { cursor: disabled ? 'default' : 'pointer', textOverflow: 'ellipsis', minWidth: 0 } }}
        sx={single ? { cursor: disabled ? 'default' : 'pointer' } : { flexWrap: 'wrap', gap: 0.5, cursor: disabled ? 'default' : 'pointer' }}
        value={single ? singleText : undefined}
        startAdornment={
          !single && props.value.length > 0 ? (
            <>
              {props.value.map((id) => (
                <Chip
                  key={id}
                  size="small"
                  label={pathMap[id] ?? id}
                  onDelete={disabled ? undefined : () => props.onChange(props.value.filter((v) => v !== id))}
                  onMouseDown={(e) => e.stopPropagation()}
                />
              ))}
            </>
          ) : undefined
        }
        endAdornment={
          single ? (
            <InputAdornment position="end" sx={{ mr: -0.5 }}>
              {hasValue && !disabled && (
                <IconButton
                  size="small"
                  edge="end"
                  aria-label="clear"
                  onMouseDown={(e) => e.stopPropagation()}
                  onClick={(e) => { e.stopPropagation(); props.onChange(null) }}
                >
                  <ClearIcon fontSize="small" />
                </IconButton>
              )}
              <ArrowDropDownIcon color="action" />
            </InputAdornment>
          ) : undefined
        }
      />
      {helperText && <FormHelperText>{helperText}</FormHelperText>}
      <Popover
        open={open}
        anchorEl={anchorRef.current}
        onClose={() => setOpen(false)}
        anchorOrigin={{ vertical: 'bottom', horizontal: 'left' }}
        transformOrigin={{ vertical: 'top', horizontal: 'left' }}
        slotProps={{ paper: { sx: { mt: 0.5, maxWidth: '90vw', overflowX: 'auto' } } }}
      >
        {departments.length === 0 ? (
          <Box sx={{ px: 2, py: 1.5, minWidth: 160 }}>
            <Typography variant="body2" color="text.secondary">
              {t('common.empty.noRecords')}
            </Typography>
          </Box>
        ) : (
          <Box sx={{ display: 'flex', maxHeight: 320 }}>
            {columns.map((nodes, level) => (
              <List
                key={level}
                dense
                disablePadding
                sx={{ minWidth: 180, py: 0.5, overflowY: 'auto', borderLeft: level ? '1px solid' : 'none', borderColor: 'divider' }}
              >
                {nodes.map((node) => {
                  const hasChildren = !!node.children?.length
                  const selected = isSelected(node.id)
                  return (
                    <ListItemButton
                      key={node.id}
                      selected={expanded[level] === node.id}
                      onClick={() => clickRow(level, node)}
                      sx={{ pl: single ? 1.5 : 0.5, py: 0.5 }}
                    >
                      {!single && (
                        <Checkbox
                          size="small"
                          checked={selected}
                          onClick={(e) => e.stopPropagation()}
                          onChange={() => toggle(node.id)}
                          sx={{ p: 0.5 }}
                        />
                      )}
                      <ListItemText
                        primary={node.name}
                        slotProps={{ primary: { noWrap: true, sx: single && selected ? { fontWeight: 600, color: 'primary.main' } : undefined } }}
                      />
                      {single && selected && <CheckIcon fontSize="small" color="primary" sx={{ ml: 1 }} />}
                      {hasChildren && <ChevronRightIcon fontSize="small" color="action" />}
                    </ListItemButton>
                  )
                })}
                {level === 0 && single && props.showUnassigned && (
                  <ListItemButton
                    key={-1}
                    selected={props.value === -1}
                    onClick={() => {
                      props.onChange(-1)
                      setOpen(false)
                    }}
                    sx={{ pl: 1.5, py: 0.5, borderTop: '1px solid', borderColor: 'divider', mt: 0.5 }}
                  >
                    <ListItemText
                      primary={props.unassignedLabel || t('common.option.noData', { defaultValue: '无数据' })}
                      slotProps={{
                        primary: {
                          noWrap: true,
                          sx: props.value === -1 ? { fontWeight: 600, color: 'primary.main' } : { color: 'text.secondary' },
                        },
                      }}
                    />
                    {props.value === -1 && <CheckIcon fontSize="small" color="primary" sx={{ ml: 1 }} />}
                  </ListItemButton>
                )}
              </List>
            ))}
          </Box>
        )}
      </Popover>
    </FormControl>
  )
}
