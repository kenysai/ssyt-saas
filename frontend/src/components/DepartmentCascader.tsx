import { useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Checkbox, Input, Popover, Tag } from 'antd'
import { CheckIcon, ChevronRightIcon, CloseIcon, ExpandMoreIcon, ICON_SIZE } from '@/ui/icons'
import { Box, Text, sxClass, type SxObject } from '@/ui'
import palette from '@/theme/palette'
import type { Department } from '@/modules/organization/api'

interface DepartmentCascaderBaseProps {
  departments: Department[]
  label: string
  // The name drawn inside the trigger box. `label` is the name a screen reader hears; a filter row, where nothing
  // else says what the box is, is the caller that also wants it on screen. Left unset, nothing is drawn.
  prefix?: string
  disabled?: boolean
  error?: boolean
  helperText?: string
  fullWidth?: boolean
  size?: 'small' | 'medium'
  // The box in a filter row, in px. A single select's box is fixed at it: it shows the chosen path truncated, with
  // the whole one on its title, so a long department name cannot push the rest of the row around. A multi select's
  // box grows with the chips it holds, so there the number is only a floor.
  width?: number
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

// The trigger looks like a form control: a bordered box that wraps the chosen chips and an
// input the click opens the picker from. The boxes are built from one set of declarations;
// the multi one wraps and grows with its chips, the single one stays at the theme's control
// height on one line, level with the controls beside it in a filter row.
const TRIGGER: SxObject = {
  display: 'flex',
  alignItems: 'center',
  gap: 1,
  px: 1,
  borderRadius: '6px',
  border: '1px solid',
  borderColor: palette.divider,
  backgroundColor: '#FFFFFF',
  cursor: 'pointer',
  transition: 'border-color 120ms, box-shadow 120ms',
  '&:hover': { borderColor: palette.primary.main },
  '&:focus-within': { borderColor: palette.primary.main, boxShadow: '0 0 0 2px rgba(79, 70, 229, 0.12)' },
}

const triggerClass = sxClass({ ...TRIGGER, flexWrap: 'wrap', minHeight: 34, py: 0.25 })

const singleTriggerClass = sxClass({ ...TRIGGER, height: 32, boxSizing: 'border-box' })

const columnClass = sxClass({
  minWidth: 180,
  maxHeight: 320,
  overflowY: 'auto',
  py: 0.5,
  borderLeft: '1px solid',
  borderColor: palette.divider,
})

const rowClass = sxClass({
  display: 'flex',
  alignItems: 'center',
  gap: 1,
  px: 1.5,
  py: 0.75,
  cursor: 'pointer',
  borderRadius: '4px',
  '&:hover': { backgroundColor: palette.grey[50] },
  '&:focus-visible': { outline: `2px solid ${palette.primary.main}`, outlineOffset: -2 },
})

const rowExpandedClass = sxClass({ backgroundColor: 'rgba(79, 70, 229, 0.10)' })

// Cascading department picker: one column per tree level. `multiple` (default):
// clicking a row with children expands it, the checkbox selects it (any node can
// be selected, not only leaves) and the value shows as chips. `multiple={false}`:
// a single select without a radio dot — clicking a row selects it (and expands
// its children so the choice can be narrowed), a leaf closes the popover; the
// selected row gets a check mark, and the value can be cleared (empty = "all").
export function DepartmentCascader(props: DepartmentCascaderProps) {
  const { departments, label, prefix, disabled, error, helperText, fullWidth, size, width } = props
  const { t } = useTranslation()
  const anchorRef = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)
  const [expanded, setExpanded] = useState<number[]>([]) // expanded node id per level

  // Esc closes the picker wherever the focus happens to be inside it. It is taken in the capture
  // phase and stopped there, so the dialog or drawer holding the picker stays open: Esc belongs to
  // the innermost open layer.
  useEffect(() => {
    if (!open) return
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return
      event.stopPropagation()
      setOpen(false)
    }
    document.addEventListener('keydown', onKeyDown, true)
    return () => document.removeEventListener('keydown', onKeyDown, true)
  }, [open])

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
  const singleText = single && props.value != null ? pathMap[props.value] ?? '' : ''
  const widthStyle = fullWidth
    ? { width: '100%' }
    : single
      ? { width: width ?? 130 }
      : width
        ? { minWidth: width }
        : undefined

  const row = (level: number, node: Department) => {
    const hasChildren = !!node.children?.length
    const selected = isSelected(node.id)
    return (
      <Box
        key={node.id}
        role="button"
        tabIndex={0}
        aria-label={node.name}
        aria-expanded={hasChildren ? expanded[level] === node.id : undefined}
        className={`${rowClass}${expanded[level] === node.id ? ` ${rowExpandedClass}` : ''}`}
        onClick={(event) => {
          // the checkbox selects the node; the row around it expands it
          if ((event.target as HTMLElement).closest('.ant-checkbox-wrapper')) return
          clickRow(level, node)
        }}
        onKeyDown={(event) => {
          if (event.key === 'Enter' || event.key === ' ') {
            event.preventDefault()
            clickRow(level, node)
          }
        }}
      >
        {!single && (
          <Box component="span" sx={{ display: 'inline-flex' }} onClick={(event) => event.stopPropagation()}>
            <Checkbox checked={selected} aria-label={node.name} onChange={() => toggle(node.id)} />
          </Box>
        )}
        <Text
          variant="body2"
          component="span"
          noWrap
          sx={{
            flex: 1,
            minWidth: 0,
            ...(single && selected ? { fontWeight: 600, color: palette.primary.main } : undefined),
          }}
        >
          {node.name}
        </Text>
        {single && selected && (
          <Box component="span" data-testid="CheckIcon" sx={{ display: 'inline-flex', color: palette.primary.main }}>
            <CheckIcon aria-hidden />
          </Box>
        )}
        {hasChildren && (
          <Box component="span" sx={{ display: 'inline-flex', color: palette.text.secondary }}>
            <ChevronRightIcon aria-hidden style={{ fontSize: ICON_SIZE.widget }} />
          </Box>
        )}
      </Box>
    )
  }

  return (
    <Box sx={{ display: 'block', ...widthStyle }}>
      <Popover
        open={open}
        onOpenChange={(next) => setOpen(disabled ? false : next)}
        trigger="click"
        placement="bottomLeft"
        arrow={false}
        styles={{ content: { padding: 0 } }}
        content={
          <Box role="presentation" sx={{ overflowX: 'auto', maxWidth: '90vw' }}>
            {departments.length === 0 ? (
              <Box sx={{ px: 2, py: 1.5, minWidth: 160 }}>
                <Text variant="body2" color="text.secondary">{t('common.empty.noRecords')}</Text>
              </Box>
            ) : (
              <Box sx={{ display: 'flex', maxHeight: 320 }}>
                {columns.map((nodes, level) => (
                  <Box key={level} className={level ? columnClass : sxClass({ minWidth: 180, maxHeight: 320, overflowY: 'auto', py: 0.5 })}>
                    {nodes.map((node) => row(level, node))}
                    {level === 0 && single && props.showUnassigned && (
                      <Box
                        role="button"
                        tabIndex={0}
                        className={rowClass}
                        onClick={() => {
                          props.onChange(-1)
                          setOpen(false)
                        }}
                        onKeyDown={(event) => {
                          if (event.key === 'Enter' || event.key === ' ') {
                            event.preventDefault()
                            props.onChange(-1)
                            setOpen(false)
                          }
                        }}
                        sx={{ borderTop: '1px solid', borderColor: palette.divider, mt: 0.5 }}
                      >
                        <Text
                          variant="body2"
                          component="span"
                          noWrap
                          sx={{
                            flex: 1,
                            minWidth: 0,
                            ...(props.value === -1
                              ? { fontWeight: 600, color: palette.primary.main }
                              : { color: 'text.secondary' }),
                          }}
                        >
                          {props.unassignedLabel || t('common.option.noData', { defaultValue: '无数据' })}
                        </Text>
                        {props.value === -1 && (
                          <Box component="span" data-testid="CheckIcon" sx={{ display: 'inline-flex', color: palette.primary.main }}>
                            <CheckIcon aria-hidden />
                          </Box>
                        )}
                      </Box>
                    )}
                  </Box>
                ))}
              </Box>
            )}
          </Box>
        }
      >
        <div
          ref={anchorRef}
          className={single ? singleTriggerClass : triggerClass}
          style={widthStyle}
          onClick={openPopover}
        >
          {!single &&
            props.value.map((id) => (
              <Tag
                key={id}
                closable={!disabled}
                onClose={(event) => {
                  event.preventDefault()
                  event.stopPropagation()
                  props.onChange(props.value.filter((v) => v !== id))
                }}
                style={{ marginInlineEnd: 0, maxWidth: 220, overflow: 'hidden', textOverflow: 'ellipsis' }}
              >
                {pathMap[id] ?? id}
              </Tag>
            ))}
          <Input
            aria-haspopup="true"
            aria-label={label}
            aria-expanded={open}
            readOnly
            variant="borderless"
            prefix={prefix}
            size={size === 'small' ? 'small' : 'middle'}
            placeholder={single || prefix ? undefined : label}
            value={single ? singleText : undefined}
            title={singleText || undefined}
            disabled={disabled}
            style={{ flex: 1, minWidth: 60, paddingInline: 0, cursor: disabled ? 'default' : 'pointer' }}
            suffix={
              single ? (
                <Box component="span" sx={{ display: 'inline-flex', alignItems: 'center', gap: 0.5, color: 'text.secondary' }}>
                  {hasValue && !disabled && (
                    <Button
                      type="text"
                      size="small"
                      aria-label={t('common.action.clear')}
                      icon={<CloseIcon aria-hidden />}
                      onClick={(event) => {
                        event.stopPropagation()
                        props.onChange(null)
                      }}
                    />
                  )}
                  <ExpandMoreIcon style={{ fontSize: ICON_SIZE.widget }} aria-hidden />
                </Box>
              ) : (
                <ExpandMoreIcon style={{ fontSize: ICON_SIZE.widget, color: palette.text.secondary }} aria-hidden />
              )
            }
          />
        </div>
      </Popover>
      {helperText && (
        <Text
          variant="caption"
          sx={{ display: 'block', mt: 0.5, color: error ? palette.error.main : 'text.secondary' }}
        >
          {helperText}
        </Text>
      )}
    </Box>
  )
}
