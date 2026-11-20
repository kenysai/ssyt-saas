import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { Cascader, type CascaderAutoProps } from 'antd'
import type { DefaultOptionType } from 'antd/es/cascader'
import { Box, Text } from '@/ui'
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

// One column of the panel, in px: as wide as the columns of the picker this app drew itself were, so a department
// name of ordinary length is not cut. Its height comes from the Cascader token in the theme.
const POPUP_COLUMN = { minWidth: 180 }

// The picker is antd's Cascader: one column per level of the tree, and on the multi one a checkbox on every row, so
// any node can be a value and not only a leaf (the allocation filter counts a chosen department as covering its
// sub-departments). The work this component does is the mapping — departments to options, ids to the paths antd
// works in, the "无数据" row a caller may ask for at the foot of the tree, and the name a filter row draws in the box.
export function DepartmentCascader(props: DepartmentCascaderProps) {
  const { departments, label, prefix, disabled, error, helperText, fullWidth, width } = props
  const { t } = useTranslation()

  // In a single select an "unassigned" row may be offered, and its label is the caller's to give.
  const unassigned =
    props.multiple === false && props.showUnassigned
      ? props.unassignedLabel || t('common.option.noData', { defaultValue: '无数据' })
      : undefined

  // The ids the value holds, as one string: the tree is rebuilt when the choice changes, not on every render.
  const chosenIds = props.multiple === false ? (props.value == null ? '' : String(props.value)) : props.value.join(',')

  const { options, paths } = useMemo(() => {
    const paths: Record<number, number[]> = {}
    const walk = (nodes: Department[], parents: number[]): DefaultOptionType[] =>
      nodes.map((node) => {
        const path = [...parents, node.id]
        paths[node.id] = path
        return { value: node.id, label: node.name, children: node.children?.length ? walk(node.children, path) : undefined }
      })
    const options = walk(departments, [])
    if (unassigned) {
      paths[-1] = [-1]
      options.push({ value: -1, label: unassigned })
    }
    // A department this tree no longer holds — deleted since, or outside the reader's scope — keeps its row: the
    // picker is where that value is read, and one it cannot show is one a save would drop without saying so.
    for (const id of chosenIds ? chosenIds.split(',').map(Number) : []) {
      if (!paths[id]) {
        paths[id] = [id]
        options.push({ value: id, label: String(id) })
      }
    }
    return { options, paths }
  }, [departments, unassigned, chosenIds])

  // antd hands back the path that was chosen (or its label to draw); the callers deal in the id at its end.
  const cascaderProps: CascaderAutoProps = props.multiple === false
    ? {
        changeOnSelect: true,
        allowClear: true,
        value: props.value == null ? undefined : paths[props.value],
        onChange: (next) => {
          // Cleared, antd hands back nothing at all rather than an empty path.
          const path = (next ?? []) as (string | number)[]
          props.onChange(path.length ? Number(path[path.length - 1]) : null)
        },
        placeholder: prefix,
        displayRender: (labels) =>
          prefix ? (
            <>
              <span style={{ color: palette.text.secondary, marginInlineEnd: 4 }}>{prefix}</span>
              {labels.join(' / ')}
            </>
          ) : (
            labels.join(' / ')
          ),
      }
    : {
        multiple: true,
        // Any node is a value of its own, not only a leaf: a parent covers its sub-departments.
        checkStrictly: true,
        value: props.value.map((id) => paths[id]),
        onChange: (next) =>
          props.onChange(((next ?? []) as (string | number)[][]).map((path) => Number(path[path.length - 1]))),
        placeholder: label,
        // A chip says where the department sits, not only its own name.
        displayRender: (labels) => labels.join(' / '),
      }

  return (
    <Box sx={{ display: 'block' }}>
      <Cascader
        {...cascaderProps}
        aria-label={label}
        options={options}
        disabled={disabled}
        status={error ? 'error' : undefined}
        notFoundContent={t('common.empty.noRecords')}
        // A column of the tree keeps the width the app's own picker gave it, rather than antd's ~145 px.
        styles={{ popup: { list: POPUP_COLUMN } }}
        style={
          fullWidth
            ? { width: '100%' }
            : props.multiple === false
              ? { width: width ?? 130 }
              : width
                ? { minWidth: width }
                : undefined
        }
      />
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
