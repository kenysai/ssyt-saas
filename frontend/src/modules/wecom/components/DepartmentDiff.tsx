import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Checkbox, Modal, Tag } from 'antd'
import { Box, HiddenLabel, sxClass, Table, Td, Text, Th } from '@/ui'
import { useToast } from '@/components'
import { apiErrorMessage } from '@/utils/apiError'
import { wecomApi, type DepartmentDiffItem } from '../api'

// The difference list is a plain table: every row carries its own tick box, and the only thing it
// wants from a table component is a header that stays put while the box scrolls. It runs denser
// than the app's table rhythm (8px cells), because each row holds two tick boxes.
const HEAD = { p: 1, fontSize: 12 }
const CELL = { p: 1, verticalAlign: 'middle' } as const
const rowClass = sxClass({ '&:hover': { backgroundColor: 'grey.50' } })

// Where the mapped departments differ from WeCom, one line each. Looking changes nothing: the differences that
// should follow WeCom are ticked, and only those are taken over.
export function DepartmentDiff() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [names, setNames] = useState<Set<number>>(new Set())
  const [moves, setMoves] = useState<Set<number>>(new Set())
  const [confirm, setConfirm] = useState(false)
  const fieldId = useId()

  const { data } = useQuery({ queryKey: ['wecom', 'department-diff'], queryFn: wecomApi.sync.getDepartmentDiff })
  const view = data?.success ? data.data : null
  const items = view?.items ?? []
  const nameRows = items.filter((i) => i.name_differs)
  const moveRows = items.filter((i) => i.parent_status === 'differs')
  const chosen = names.size + moves.size

  const toggle = (set: Set<number>, setSet: (s: Set<number>) => void, id: number) => {
    const next = new Set(set)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    setSet(next)
  }

  const applyMutation = useMutation({
    mutationFn: () => wecomApi.sync.applyDepartmentDiff([...names], [...moves]),
    onSuccess: (res) => {
      if (res.success) {
        toast.success(t('wecom.deptMap.diff.toast.applied', { renamed: res.data.renamed, moved: res.data.moved }))
        if (res.data.failed.length > 0) toast.warning(t('wecom.deptMap.diff.toast.partial', { count: res.data.failed.length }))
      }
      setNames(new Set())
      setMoves(new Set())
      setConfirm(false)
      for (const key of ['department-diff', 'department-map']) queryClient.invalidateQueries({ queryKey: ['wecom', key] })
      queryClient.invalidateQueries({ queryKey: ['departments'] })
    },
    onError: (e: unknown) => {
      setConfirm(false)
      toast.error(apiErrorMessage(e, t('wecom.deptMap.diff.toast.failed')))
    },
  })

  const place = (path: string) => path || t('wecom.deptMap.diff.topLevel')

  const nameCell = (item: DepartmentDiffItem) =>
    item.name_differs ? (
      <Box sx={{ display: 'flex', alignItems: 'center' }}>
        <Checkbox
          id={`${fieldId}-name-${item.department_id}`}
          checked={names.has(item.department_id)}
          onChange={() => toggle(names, setNames, item.department_id)}
        />
        <HiddenLabel htmlFor={`${fieldId}-name-${item.department_id}`}>
          {`${t('wecom.deptMap.diff.takeName')} ${item.local_path}`}
        </HiddenLabel>
        <Text variant="body2" component="span">{item.local_name} → <strong>{item.wx_name}</strong></Text>
      </Box>
    ) : (
      <Text variant="body2" component="span" color="text.secondary">{item.local_name}</Text>
    )

  const parentCell = (item: DepartmentDiffItem) => {
    switch (item.parent_status) {
      case 'differs':
        return (
          <Box sx={{ display: 'flex', alignItems: 'center' }}>
            <Checkbox
              id={`${fieldId}-parent-${item.department_id}`}
              checked={moves.has(item.department_id)}
              onChange={() => toggle(moves, setMoves, item.department_id)}
            />
            <HiddenLabel htmlFor={`${fieldId}-parent-${item.department_id}`}>
              {`${t('wecom.deptMap.diff.takeParent')} ${item.local_path}`}
            </HiddenLabel>
            <Text variant="body2" component="span">{place(item.local_parent_path)} → <strong>{place(item.wanted_parent_path)}</strong></Text>
          </Box>
        )
      case 'cycle':
        return <Tag color="warning">{t('wecom.deptMap.diff.cycle')}</Tag>
      default:
        return <Text variant="body2" component="span" color="text.secondary">—</Text>
    }
  }

  return (
    <Box sx={{ borderTop: '1px solid', borderColor: 'divider', pt: 2 }}>
      <Text variant="subtitle2">{t('wecom.deptMap.diff.title')}</Text>
      <Text variant="body2" color="text.secondary" sx={{ mb: 1 }}>{t('wecom.deptMap.diff.hint')}</Text>

      {view && view.compared === 0 ? (
        <Alert type="info" title={t('wecom.deptMap.diff.noneMapped')} />
      ) : view && items.length === 0 ? (
        <Alert type="success" title={t('wecom.deptMap.diff.none', { compared: view.compared })} />
      ) : view ? (
        <>
          <Box sx={{ display: 'flex', gap: 1, alignItems: 'center', flexWrap: 'wrap', mb: 1 }}>
            <Text variant="body2" sx={{ flex: 1, minWidth: 240 }}>
              {t('wecom.deptMap.diff.summary', { compared: view.compared, names: nameRows.length, moves: moveRows.length })}
              {view.ambiguous > 0 && ` ${t('wecom.deptMap.diff.ambiguous', { count: view.ambiguous })}`}
            </Text>
            <Button
              disabled={nameRows.length + moveRows.length === 0}
              onClick={() => {
                setNames(new Set(nameRows.map((i) => i.department_id)))
                setMoves(new Set(moveRows.map((i) => i.department_id)))
              }}
            >
              {t('wecom.deptMap.diff.selectAll')}
            </Button>
            <Button type="primary" disabled={chosen === 0 || applyMutation.isPending} onClick={() => setConfirm(true)}>
              {t('wecom.deptMap.diff.apply', { count: chosen })}
            </Button>
          </Box>
          <Box sx={{ maxHeight: 360, overflow: 'auto', border: '1px solid', borderColor: 'divider', borderRadius: 1 }}>
            <Table sx={{ borderCollapse: 'separate', borderSpacing: 0 }}>
              <thead>
                <tr>
                  <Th sx={HEAD}>{t('wecom.deptMap.diff.column.department')}</Th>
                  <Th sx={[HEAD, { width: 300 }]}>{t('wecom.deptMap.diff.column.name')}</Th>
                  <Th sx={[HEAD, { width: 340 }]}>{t('wecom.deptMap.diff.column.parent')}</Th>
                </tr>
              </thead>
              <tbody>
                {items.map((item) => (
                  <tr key={item.department_id} className={rowClass}>
                    <Td sx={CELL}>
                      <Text variant="caption" color="text.secondary">{item.local_path}</Text>
                    </Td>
                    <Td sx={CELL}>{nameCell(item)}</Td>
                    <Td sx={CELL}>{parentCell(item)}</Td>
                  </tr>
                ))}
              </tbody>
            </Table>
          </Box>
        </>
      ) : null}

      <Modal
        open={confirm}
        title={t('wecom.deptMap.diff.confirmTitle')}
        width={480}
        onCancel={() => setConfirm(false)}
        footer={[
          <Button key="cancel" onClick={() => setConfirm(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" disabled={applyMutation.isPending} onClick={() => applyMutation.mutate()}>
            {t('common.action.confirm')}
          </Button>,
        ]}
      >
        <Text>{t('wecom.deptMap.diff.confirmBody', { names: names.size, moves: moves.size })}</Text>
        {moves.size > 0 && <Alert type="warning" style={{ marginTop: 8 }} title={t('wecom.deptMap.diff.moveWarning')} />}
      </Modal>
    </Box>
  )
}
