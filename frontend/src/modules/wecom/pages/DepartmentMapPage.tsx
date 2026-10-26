import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Alert, Autocomplete, Box, Button, Chip, Dialog, DialogActions, DialogContent, DialogTitle, Table, TableBody, TableCell,
  TableHead, TableRow, TextField, Tooltip, Typography,
} from '@mui/material'
import { useToast } from '@/components'
import { apiErrorMessage } from '@/utils/apiError'
import { DepartmentDiff } from '../components/DepartmentDiff'
import { wecomApi, type DepartmentMapChange, type DepartmentMapItem, type FillSummary, type LocalDepartmentRef } from '../api'

// Which local department each WeCom department stands for. WeCom's tree and the local one are separate, so a WeCom
// department id means nothing here until it is mapped; employees get their departments only through this.
export function DepartmentMapPage() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  // Unsaved choices: WeCom department id -> the chosen local department id, or null for "none".
  const [edits, setEdits] = useState<Record<number, number | null>>({})
  const [preview, setPreview] = useState<FillSummary | null>(null)
  const [confirmFill, setConfirmFill] = useState(false)

  const { data, isFetching } = useQuery({
    queryKey: ['wecom', 'department-map'],
    queryFn: wecomApi.sync.getDepartmentMap,
  })
  const items = useMemo(() => (data?.success ? data.data.items : []), [data])
  const departments = useMemo(() => (data?.success ? data.data.departments : []), [data])
  const byId = useMemo(() => new Map(departments.map((d) => [d.id, d])), [departments])

  // What a row is mapped to as things stand on screen: the unsaved choice if there is one, else the saved mapping.
  const current = (item: DepartmentMapItem): LocalDepartmentRef | null => {
    if (item.wx_dept_id in edits) {
      const id = edits[item.wx_dept_id]
      return id === null ? null : byId.get(id) ?? null
    }
    return item.mapped
  }

  const setChoice = (item: DepartmentMapItem, dept: LocalDepartmentRef | null) => {
    setEdits((prev) => {
      const next = { ...prev }
      const saved = item.mapped?.id ?? null
      const chosen = dept?.id ?? null
      if (chosen === saved) delete next[item.wx_dept_id] // back to what is saved: nothing to save
      else next[item.wx_dept_id] = chosen
      return next
    })
  }

  const withSuggestion = items.filter((i) => !current(i) && i.suggestion)
  const unmappedEmployees = items.filter((i) => !current(i)).reduce((n, i) => n + i.employee_count, 0)
  const mappedCount = items.filter((i) => current(i)).length
  const changes: DepartmentMapChange[] = Object.entries(edits).map(([wx, id]) => ({ wx_dept_id: Number(wx), department_id: id }))

  const saveMutation = useMutation({
    mutationFn: () => wecomApi.sync.saveDepartmentMap(changes),
    onSuccess: () => {
      toast.success(t('wecom.deptMap.toast.saved'))
      setEdits({})
      setPreview(null)
      queryClient.invalidateQueries({ queryKey: ['wecom', 'department-map'] })
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('wecom.deptMap.toast.saveFailed'))),
  })

  const previewMutation = useMutation({
    mutationFn: () => wecomApi.sync.previewEmployeeDepartments(),
    onSuccess: (res) => { if (res.success) setPreview(res.data) },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('wecom.deptMap.toast.previewFailed'))),
  })

  const applyMutation = useMutation({
    mutationFn: () => wecomApi.sync.applyEmployeeDepartments(),
    onSuccess: (res) => {
      if (res.success) toast.success(t('wecom.deptMap.toast.filled', { count: res.data.filled }))
      setConfirmFill(false)
      setPreview(null)
      queryClient.invalidateQueries({ queryKey: ['employees'] })
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('wecom.deptMap.toast.fillFailed'))),
  })

  const adoptAllSuggestions = () => {
    setEdits((prev) => {
      const next = { ...prev }
      for (const i of withSuggestion) next[i.wx_dept_id] = i.suggestion!.department.id
      return next
    })
  }

  const reasonLabel = (r: 'same_name_and_parent' | 'same_name') => t(`wecom.deptMap.reason.${r}`)

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, flex: 1, minHeight: 0, height: '100%' }}>
      <Typography variant="body2" color="text.secondary" sx={{ flexShrink: 0 }}>{t('wecom.deptMap.intro')}</Typography>

      {items.length === 0 && !isFetching ? (
        <Alert severity="info">{t('wecom.deptMap.empty')}</Alert>
      ) : (
        <>
          <Box sx={{ display: 'flex', gap: 1, alignItems: 'center', flexWrap: 'wrap', flexShrink: 0 }}>
            <Typography variant="body2" sx={{ flex: 1, minWidth: 240 }}>
              {t('wecom.deptMap.summary', { total: items.length, mapped: mappedCount, employees: unmappedEmployees })}
            </Typography>
            <Button disabled={withSuggestion.length === 0} onClick={adoptAllSuggestions}>
              {t('wecom.deptMap.adoptAll', { count: withSuggestion.length })}
            </Button>
            <Button variant="contained" disabled={changes.length === 0 || saveMutation.isPending} onClick={() => saveMutation.mutate()}>
              {t('wecom.deptMap.save', { count: changes.length })}
            </Button>
          </Box>

          <Box sx={{ flex: 1, minHeight: 280, overflow: 'auto', border: 1, borderColor: 'divider', borderRadius: 1 }}>
            <Table size="small" stickyHeader>
              <TableHead>
                <TableRow>
                  <TableCell>{t('wecom.deptMap.column.wecom')}</TableCell>
                  <TableCell align="right" sx={{ width: 90 }}>{t('wecom.deptMap.column.employees')}</TableCell>
                  <TableCell sx={{ width: 380 }}>{t('wecom.deptMap.column.local')}</TableCell>
                  <TableCell sx={{ width: 240 }}>{t('wecom.deptMap.column.hint')}</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {items.map((item) => {
                  const chosen = current(item)
                  return (
                    <TableRow key={item.wx_dept_id} hover>
                      <TableCell>
                        <Typography variant="body2" sx={{ fontWeight: 600 }}>{item.name}</Typography>
                        <Typography variant="caption" color="text.secondary">{item.path}</Typography>
                      </TableCell>
                      <TableCell align="right">{item.employee_count}</TableCell>
                      <TableCell>
                        <Autocomplete
                          size="small"
                          options={departments}
                          value={chosen}
                          getOptionLabel={(d) => d.path}
                          isOptionEqualToValue={(a, b) => a.id === b.id}
                          onChange={(_, v) => setChoice(item, v)}
                          renderInput={(params) => (
                            <TextField
                              {...params}
                              placeholder={t('wecom.deptMap.notMapped')}
                              slotProps={{ ...params.slotProps, htmlInput: { ...params.slotProps?.htmlInput, 'aria-label': `${t('wecom.deptMap.column.local')} ${item.name}` } }}
                            />
                          )}
                        />
                      </TableCell>
                      <TableCell>
                        {!chosen && item.suggestion && (
                          <Tooltip title={item.suggestion.department.path}>
                            <Chip
                              size="small"
                              color="primary"
                              variant="outlined"
                              clickable
                              label={`${t('wecom.deptMap.suggest')}: ${item.suggestion.department.name}（${reasonLabel(item.suggestion.reason)}）`}
                              onClick={() => setChoice(item, item.suggestion!.department)}
                            />
                          </Tooltip>
                        )}
                        {item.wx_dept_id in edits && <Chip size="small" color="warning" label={t('wecom.deptMap.unsaved')} />}
                        {!chosen && !item.suggestion && item.employee_count > 0 && (
                          <Chip size="small" color="warning" variant="outlined" label={t('wecom.deptMap.needsChoice')} />
                        )}
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
          </Box>

          <Box sx={{ borderTop: 1, borderColor: 'divider', pt: 2 }}>
            <Typography variant="subtitle2">{t('wecom.deptMap.fill.title')}</Typography>
            <Typography variant="body2" color="text.secondary" sx={{ mb: 1 }}>{t('wecom.deptMap.fill.hint')}</Typography>
            {changes.length > 0 && <Alert severity="info" sx={{ mb: 1 }}>{t('wecom.deptMap.fill.saveFirst')}</Alert>}
            <Button variant="outlined" disabled={changes.length > 0 || previewMutation.isPending} onClick={() => previewMutation.mutate()}>
              {t('wecom.deptMap.fill.preview')}
            </Button>
            {preview && (
              <Box sx={{ mt: 2 }}>
                <Alert severity={preview.filled > 0 ? 'success' : 'info'} sx={{ mb: 1 }}>
                  {t('wecom.deptMap.fill.result', { filled: preview.filled, unmapped: preview.unmapped, unknown: preview.unknown, have: preview.already_have })}
                </Alert>
                {(preview.filled_samples ?? []).length > 0 && (
                  <Box sx={{ mb: 1 }}>
                    <Typography variant="caption" color="text.secondary">{t('wecom.deptMap.fill.samples')}</Typography>
                    {(preview.filled_samples ?? []).map((s) => (
                      <Typography key={s.employee_id} variant="body2">{s.name} → {(s.to ?? []).join('、')}</Typography>
                    ))}
                  </Box>
                )}
                {(preview.unmapped_samples ?? []).length > 0 && (
                  <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mb: 1 }}>
                    {t('wecom.deptMap.fill.unmappedSamples', { names: (preview.unmapped_samples ?? []).map((s) => s.name).join('、') })}
                  </Typography>
                )}
                <Button variant="contained" disabled={preview.filled === 0} onClick={() => setConfirmFill(true)}>
                  {t('wecom.deptMap.fill.apply', { count: preview.filled })}
                </Button>
              </Box>
            )}
          </Box>

          <DepartmentDiff />
        </>
      )}

      <Dialog open={confirmFill} onClose={() => setConfirmFill(false)}>
        <DialogTitle>{t('wecom.deptMap.fill.confirmTitle')}</DialogTitle>
        <DialogContent>
          <Typography>{t('wecom.deptMap.fill.confirmBody', { count: preview?.filled ?? 0 })}</Typography>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setConfirmFill(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" disabled={applyMutation.isPending} onClick={() => applyMutation.mutate()}>
            {t('common.action.confirm')}
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}
