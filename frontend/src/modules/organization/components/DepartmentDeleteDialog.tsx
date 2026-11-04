import { useState } from 'react'
import { Alert, Autocomplete, Box, Button, CircularProgress, Dialog, DialogActions, DialogContent, DialogTitle, TextField, Typography } from '@mui/material'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { departmentApi, type Department } from '../api'
import { flattenWithPath } from '../deptTree'
import { useToast } from '@/components'
import { apiErrorMessage } from '@/utils/apiError'

interface DepartmentDeleteDialogProps {
  // The department to delete; null while the dialog is closed.
  department: Department | null
  // The whole tree: where the people of the department can go.
  departments: Department[]
  onClose: () => void
  onDeleted: (id: number) => void
}

// Deleting a department: one with sub-departments is refused; one with people (or WeCom mappings) in it needs a
// department to hand them to.
export function DepartmentDeleteDialog({ department, departments, onClose, onDeleted }: DepartmentDeleteDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [moveTo, setMoveTo] = useState<{ id: number; path: string } | null>(null) // where the people of a deleted department go

  // What is still in the department being deleted decides what the dialog asks.
  const { data: usageData, isLoading: usageLoading } = useQuery({
    queryKey: ['departments', 'usage', department?.id],
    queryFn: () => departmentApi.usage(department!.id),
    enabled: !!department,
    gcTime: 0,
  })
  const usage = usageData?.success ? usageData.data : null
  const inUse = !!usage && (usage.member_count > 0 || usage.mapping_count > 0)
  // Projects are not handed over with the people: while the department is their BU, it cannot go at all.
  const hasProjects = !!usage && usage.project_count > 0

  const close = () => {
    setMoveTo(null)
    onClose()
  }

  const deleteMutation = useMutation({
    mutationFn: ({ id, to }: { id: number; to?: number }) => departmentApi.delete(id, to),
    onSuccess: (_, { id }) => {
      toast.success(t('deptSettings.toast.deleteSuccess'))
      queryClient.invalidateQueries({ queryKey: ['departments'] })
      queryClient.invalidateQueries({ queryKey: ['employees'] })
      onDeleted(id)
      close()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('deptSettings.toast.deleteFailed'))),
  })

  return (
    <Dialog open={!!department} onClose={close} maxWidth="sm" fullWidth>
      <DialogTitle>{t('deptSettings.delete.title')}</DialogTitle>
      <DialogContent>
        {usageLoading || !usage ? (
          <Box sx={{ display: 'flex', justifyContent: 'center', py: 2 }}><CircularProgress size={24} /></Box>
        ) : hasProjects ? (
          <Alert severity="warning">{t('deptSettings.delete.hasProjects', { name: department?.name, count: usage.project_count })}</Alert>
        ) : usage.child_count > 0 ? (
          <Alert severity="warning">{t('deptSettings.delete.hasChildren', { name: department?.name })}</Alert>
        ) : inUse ? (
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <Alert severity="info">
              {t('deptSettings.delete.inUse', { name: department?.name, members: usage.member_count, mappings: usage.mapping_count })}
            </Alert>
            <Autocomplete
              options={flattenWithPath(departments).filter((d) => d.id !== department?.id)}
              value={moveTo ? { id: moveTo.id, name: '', path: moveTo.path } : null}
              onChange={(_, v) => setMoveTo(v ? { id: v.id, path: v.path } : null)}
              getOptionLabel={(d) => d.path}
              isOptionEqualToValue={(a, b) => a.id === b.id}
              renderInput={(params) => <TextField {...params} required autoFocus label={t('deptSettings.delete.moveTo')} />}
            />
          </Box>
        ) : (
          <Typography>{t('deptSettings.delete.confirm', { name: department?.name })}</Typography>
        )}
      </DialogContent>
      <DialogActions>
        <Button onClick={close}>{t('common.action.cancel')}</Button>
        <Button
          variant="contained"
          color="error"
          disabled={!usage || hasProjects || usage.child_count > 0 || deleteMutation.isPending || (inUse && !moveTo)}
          onClick={() => department && deleteMutation.mutate({ id: department.id, to: moveTo?.id })}
        >
          {inUse && !hasProjects ? t('deptSettings.delete.confirmMove') : t('common.action.delete')}
        </Button>
      </DialogActions>
    </Dialog>
  )
}
