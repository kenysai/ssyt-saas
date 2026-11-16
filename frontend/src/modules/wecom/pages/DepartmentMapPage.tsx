import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Modal, Select, Tag, Tooltip } from 'antd'
import { useToast } from '@/components'
import { Box, Table, Td, Text, Th } from '@/ui'
import { apiErrorMessage } from '@/utils/apiError'
import { DepartmentDiff } from '../components/DepartmentDiff'
import { wecomApi, type DepartmentMapChange, type DepartmentMapItem, type FillSummary, type LocalDepartmentRef } from '../api'
import { listJoin } from '@/utils/list'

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
      <Text variant="body2" color="text.secondary" sx={{ flexShrink: 0 }}>{t('wecom.deptMap.intro')}</Text>

      {items.length === 0 && !isFetching ? (
        <Alert type="info" title={t('wecom.deptMap.empty')} />
      ) : (
        <>
          <Box sx={{ display: 'flex', gap: 1, alignItems: 'center', flexWrap: 'wrap', flexShrink: 0 }}>
            <Text variant="body2" sx={{ flex: 1, minWidth: 240 }}>
              {t('wecom.deptMap.summary', { total: items.length, mapped: mappedCount, employees: unmappedEmployees })}
            </Text>
            <Button disabled={withSuggestion.length === 0} onClick={adoptAllSuggestions}>
              {t('wecom.deptMap.adoptAll', { count: withSuggestion.length })}
            </Button>
            <Button type="primary" disabled={changes.length === 0 || saveMutation.isPending} onClick={() => saveMutation.mutate()}>
              {t('wecom.deptMap.save', { count: changes.length })}
            </Button>
          </Box>

          <Box sx={{ flex: 1, minHeight: 280, overflow: 'auto', border: 1, borderColor: 'divider', borderRadius: 1 }}>
            <Table>
              <thead>
                <tr>
                  <Th>{t('wecom.deptMap.column.wecom')}</Th>
                  <Th align="right" sx={{ width: 90 }}>{t('wecom.deptMap.column.employees')}</Th>
                  <Th sx={{ width: 380 }}>{t('wecom.deptMap.column.local')}</Th>
                  <Th sx={{ width: 240 }}>{t('wecom.deptMap.column.hint')}</Th>
                </tr>
              </thead>
              <tbody>
                {items.map((item) => {
                  const chosen = current(item)
                  return (
                    <tr key={item.wx_dept_id}>
                      <Td>
                        <Text variant="body2" sx={{ fontWeight: 600 }}>{item.name}</Text>
                        <Text variant="caption" color="text.secondary">{item.path}</Text>
                      </Td>
                      <Td align="right">{item.employee_count}</Td>
                      <Td>
                        <Select
                          showSearch
                          optionFilterProp="label"
                          placeholder={t('wecom.deptMap.notMapped')}
                          aria-label={`${t('wecom.deptMap.column.local')} ${item.name}`}
                          value={chosen?.id ?? undefined}
                          options={departments.map((d) => ({ value: d.id, label: d.path }))}
                          onChange={(id: number) => setChoice(item, byId.get(id) ?? null)}
                          style={{ width: '100%' }}
                        />
                      </Td>
                      <Td>
                        {!chosen && item.suggestion && (
                          <Tooltip title={item.suggestion.department.path}>
                            <Tag
                              color="processing"
                              role="button"
                              onClick={() => setChoice(item, item.suggestion!.department)}
                            >
                              {`${t('wecom.deptMap.suggest')}: ${item.suggestion.department.name}（${reasonLabel(item.suggestion.reason)}）`}
                            </Tag>
                          </Tooltip>
                        )}
                        {item.wx_dept_id in edits && <Tag color="warning">{t('wecom.deptMap.unsaved')}</Tag>}
                        {!chosen && !item.suggestion && item.employee_count > 0 && (
                          <Tag color="warning">{t('wecom.deptMap.needsChoice')}</Tag>
                        )}
                      </Td>
                    </tr>
                  )
                })}
              </tbody>
            </Table>
          </Box>

          <Box sx={{ borderTop: 1, borderColor: 'divider', pt: 2 }}>
            <Text variant="subtitle2">{t('wecom.deptMap.fill.title')}</Text>
            <Text variant="body2" color="text.secondary" sx={{ mb: 1 }}>{t('wecom.deptMap.fill.hint')}</Text>
            {changes.length > 0 && <Alert type="info" style={{ marginBottom: 8 }} title={t('wecom.deptMap.fill.saveFirst')} />}
            <Button variant="outlined" disabled={changes.length > 0 || previewMutation.isPending} onClick={() => previewMutation.mutate()}>
              {t('wecom.deptMap.fill.preview')}
            </Button>
            {preview && (
              <Box sx={{ mt: 2 }}>
                <Alert
                  type={preview.filled > 0 ? 'success' : 'info'}
                  style={{ marginBottom: 8 }}
                  title={t('wecom.deptMap.fill.result', { filled: preview.filled, unmapped: preview.unmapped, unknown: preview.unknown, have: preview.already_have })}
                />
                {(preview.filled_samples ?? []).length > 0 && (
                  <Box sx={{ mb: 1 }}>
                    <Text variant="caption" color="text.secondary">{t('wecom.deptMap.fill.samples')}</Text>
                    {(preview.filled_samples ?? []).map((s) => (
                      <Text key={s.employee_id} variant="body2">{s.name} → {listJoin(s.to ?? [])}</Text>
                    ))}
                  </Box>
                )}
                {(preview.unmapped_samples ?? []).length > 0 && (
                  <Text variant="caption" color="text.secondary" sx={{ display: 'block', mb: 1 }}>
                    {t('wecom.deptMap.fill.unmappedSamples', { names: listJoin((preview.unmapped_samples ?? []).map((s) => s.name)) })}
                  </Text>
                )}
                <Button type="primary" disabled={preview.filled === 0} onClick={() => setConfirmFill(true)}>
                  {t('wecom.deptMap.fill.apply', { count: preview.filled })}
                </Button>
              </Box>
            )}
          </Box>

          <DepartmentDiff />
        </>
      )}

      <Modal
        open={confirmFill}
        title={t('wecom.deptMap.fill.confirmTitle')}
        onCancel={() => setConfirmFill(false)}
        footer={[
          <Button key="cancel" onClick={() => setConfirmFill(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" disabled={applyMutation.isPending} onClick={() => applyMutation.mutate()}>
            {t('common.action.confirm')}
          </Button>,
        ]}
      >
        <Text>{t('wecom.deptMap.fill.confirmBody', { count: preview?.filled ?? 0 })}</Text>
      </Modal>
    </Box>
  )
}
