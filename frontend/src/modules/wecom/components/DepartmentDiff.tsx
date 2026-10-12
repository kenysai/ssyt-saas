import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Alert, Box, Button, Checkbox, Chip, Dialog, DialogActions, DialogContent, DialogTitle, Table, TableBody, TableCell, TableHead,
  TableRow, Typography,
} from '@mui/material'
import { useToast } from '@/components'
import { apiErrorMessage } from '@/utils/password'
import { wecomApi, type DepartmentDiffItem } from '../api'

// Where the mapped departments differ from WeCom, one line each. Looking changes nothing: the differences that
// should follow WeCom are ticked, and only those are taken over.
export function DepartmentDiff() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [names, setNames] = useState<Set<number>>(new Set())
  const [moves, setMoves] = useState<Set<number>>(new Set())
  const [confirm, setConfirm] = useState(false)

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
          size="small"
          checked={names.has(item.department_id)}
          onChange={() => toggle(names, setNames, item.department_id)}
          slotProps={{ input: { 'aria-label': `${t('wecom.deptMap.diff.takeName')} ${item.local_path}` } }}
        />
        <Typography variant="body2">{item.local_name} → <strong>{item.wx_name}</strong></Typography>
      </Box>
    ) : (
      <Typography variant="body2" color="text.secondary">{item.local_name}</Typography>
    )

  const parentCell = (item: DepartmentDiffItem) => {
    switch (item.parent_status) {
      case 'differs':
        return (
          <Box sx={{ display: 'flex', alignItems: 'center' }}>
            <Checkbox
              size="small"
              checked={moves.has(item.department_id)}
              onChange={() => toggle(moves, setMoves, item.department_id)}
              slotProps={{ input: { 'aria-label': `${t('wecom.deptMap.diff.takeParent')} ${item.local_path}` } }}
            />
            <Typography variant="body2">{place(item.local_parent_path)} → <strong>{place(item.wanted_parent_path)}</strong></Typography>
          </Box>
        )
      case 'cycle':
        return <Chip size="small" color="warning" variant="outlined" label={t('wecom.deptMap.diff.cycle')} />
      default:
        return <Typography variant="body2" color="text.secondary">—</Typography>
    }
  }

  return (
    <Box sx={{ borderTop: 1, borderColor: 'divider', pt: 2 }}>
      <Typography variant="subtitle2">{t('wecom.deptMap.diff.title')}</Typography>
      <Typography variant="body2" color="text.secondary" sx={{ mb: 1 }}>{t('wecom.deptMap.diff.hint')}</Typography>

      {view && view.compared === 0 ? (
        <Alert severity="info">{t('wecom.deptMap.diff.noneMapped')}</Alert>
      ) : view && items.length === 0 ? (
        <Alert severity="success">{t('wecom.deptMap.diff.none', { compared: view.compared })}</Alert>
      ) : view ? (
        <>
          <Box sx={{ display: 'flex', gap: 1, alignItems: 'center', flexWrap: 'wrap', mb: 1 }}>
            <Typography variant="body2" sx={{ flex: 1, minWidth: 240 }}>
              {t('wecom.deptMap.diff.summary', { compared: view.compared, names: nameRows.length, moves: moveRows.length })}
              {view.ambiguous > 0 && ` ${t('wecom.deptMap.diff.ambiguous', { count: view.ambiguous })}`}
            </Typography>
            <Button
              disabled={nameRows.length + moveRows.length === 0}
              onClick={() => {
                setNames(new Set(nameRows.map((i) => i.department_id)))
                setMoves(new Set(moveRows.map((i) => i.department_id)))
              }}
            >
              {t('wecom.deptMap.diff.selectAll')}
            </Button>
            <Button variant="contained" disabled={chosen === 0 || applyMutation.isPending} onClick={() => setConfirm(true)}>
              {t('wecom.deptMap.diff.apply', { count: chosen })}
            </Button>
          </Box>
          <Box sx={{ maxHeight: 360, overflow: 'auto', border: 1, borderColor: 'divider', borderRadius: 1 }}>
            <Table size="small" stickyHeader>
              <TableHead>
                <TableRow>
                  <TableCell>{t('wecom.deptMap.diff.column.department')}</TableCell>
                  <TableCell sx={{ width: 300 }}>{t('wecom.deptMap.diff.column.name')}</TableCell>
                  <TableCell sx={{ width: 340 }}>{t('wecom.deptMap.diff.column.parent')}</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {items.map((item) => (
                  <TableRow key={item.department_id} hover>
                    <TableCell><Typography variant="caption" color="text.secondary">{item.local_path}</Typography></TableCell>
                    <TableCell>{nameCell(item)}</TableCell>
                    <TableCell>{parentCell(item)}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </Box>
        </>
      ) : null}

      <Dialog open={confirm} onClose={() => setConfirm(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('wecom.deptMap.diff.confirmTitle')}</DialogTitle>
        <DialogContent>
          <Typography>{t('wecom.deptMap.diff.confirmBody', { names: names.size, moves: moves.size })}</Typography>
          {moves.size > 0 && <Alert severity="warning" sx={{ mt: 1 }}>{t('wecom.deptMap.diff.moveWarning')}</Alert>}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setConfirm(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" disabled={applyMutation.isPending} onClick={() => applyMutation.mutate()}>
            {t('common.action.confirm')}
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}
