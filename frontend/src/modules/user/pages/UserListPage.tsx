import { useState, useMemo, useCallback } from 'react'
import { useQuery, useMutation, useQueryClient, keepPreviousData } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import {
  Card,
  Box,
  Button,
  TextField,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  Chip,
  FormControl,
  InputLabel,
  Select,
  MenuItem,
  Menu,
  ListItemIcon,
  ListItemText,
  IconButton,
  Tooltip,
  Alert,
  Typography,
  Autocomplete,
} from '@mui/material'
import {
  Add as AddIcon,
  Refresh as RefreshIcon,
  Edit as EditIcon,
  Delete as DeleteIcon,
  AdminPanelSettings as RoleIcon,
  MoreVert as MoreVertIcon,
  Block as BlockIcon,
  CheckCircle as EnableIcon,
  Link as LinkIcon,
  ContentCopy as CopyIcon,
} from '@mui/icons-material'
import { GridColDef, type GridSortModel } from '@mui/x-data-grid'
import { userApi, type User, type Role } from '../api'
import { employeeApi, type EmployeeOption } from '@/modules/employee/api'
import { useToast, PageToolbar, DataTable, ListPageShell, InfoHint, DEFAULT_PAGE_SIZE, PAGE_SIZE_OPTIONS } from '@/components'
import { apiErrorMessage } from '@/utils/apiError'
import { useAuthStore } from '@/store/authStore'
import { useDebouncedValue } from '@/hooks/useDebouncedValue'
import { sortParams } from '@/utils/tableSort'

// The server answers with a full link when it knows the public address and with the
// path otherwise; either way the admin gets something that opens in a browser.
function absoluteLink(link: { url: string; path: string }): string {
  return /^https?:\/\//.test(link.url) ? link.url : `${window.location.origin}${link.path}`
}

export function UserListPage({ embedded = false }: { embedded?: boolean }) {
  const [search, setSearch] = useState('')
  const debouncedSearch = useDebouncedValue(search)
  const [statusFilter, setStatusFilter] = useState('')
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: DEFAULT_PAGE_SIZE })
  const [sortModel, setSortModel] = useState<GridSortModel>([])

  // Role assignment dialog
  const [roleDialogOpen, setRoleDialogOpen] = useState(false)
  const [selectedUser, setSelectedUser] = useState<User | null>(null)
  const [selectedRoleIds, setSelectedRoleIds] = useState<number[]>([])

  // Create user dialog. A new account has no password: its owner activates it with a
  // one-time link and signs in with a Passkey, so the form only asks who they are.
  const [createDialogOpen, setCreateDialogOpen] = useState(false)
  const [newUserForm, setNewUserForm] = useState<{ username: string; name: string; employee_id?: number }>({ username: '', name: '' })

  // The activation link just issued. It is shown once (the server keeps only a hash),
  // so the dialog stays until the admin has copied it.
  const [issuedLink, setIssuedLink] = useState<{ name: string; url: string; expires_at: string } | null>(null)

  // Edit user dialog
  const [editDialogOpen, setEditDialogOpen] = useState(false)
  const [editUserForm, setEditUserForm] = useState<{ id: string; name: string; employee_id: number | null }>({ id: '', name: '', employee_id: null })

  // Delete user dialog
  const [deleteDialogOpen, setDeleteDialogOpen] = useState(false)
  const [userToDelete, setUserToDelete] = useState<User | null>(null)

  // User detail dialog
  const [detailDialogOpen, setDetailDialogOpen] = useState(false)
  const [userDetailId, setUserDetailId] = useState<string | null>(null)

  const [rowMenuAnchor, setRowMenuAnchor] = useState<null | HTMLElement>(null)
  const [rowMenuUser, setRowMenuUser] = useState<User | null>(null)

  const toast = useToast()
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  // Backend /api/users, /api/roles, /api/permissions all require the admin role.
  const isAdmin = useAuthStore(s => !!s.user?.roles?.includes('admin'))

  const { data: usersData, isLoading: loading } = useQuery({
    queryKey: ['users', debouncedSearch, statusFilter, paginationModel, sortModel],
    queryFn: () => userApi.listUsers({
      status: statusFilter || undefined,
      search: debouncedSearch || undefined,
      ...sortParams(sortModel),
      page: paginationModel.page + 1,
      page_size: paginationModel.pageSize,
    }),
    placeholderData: keepPreviousData,
  })

  const { data: rolesData } = useQuery({
    queryKey: ['roles'],
    queryFn: () => userApi.listRoles(),
  })

  const { data: employeeOptionsData } = useQuery({
    queryKey: ['employee-options', 'user-bind'],
    queryFn: () => employeeApi.options({ status: '', limit: 5000 }),
    enabled: createDialogOpen || editDialogOpen,
  })
  const employeeOptions: EmployeeOption[] = employeeOptionsData?.data ?? []

  const users = usersData?.data?.items ?? []
  const total = usersData?.data?.total ?? 0
  const roles = rolesData?.data?.items ?? []

  const { data: userDetailData, isFetching: detailFetching } = useQuery({
    queryKey: ['users', userDetailId],
    queryFn: () => userApi.getUser(userDetailId!),
    enabled: userDetailId !== null,
  })
  const detailLoading = detailDialogOpen && detailFetching && userDetailData === undefined

  const invalidateUsers = () => queryClient.invalidateQueries({ queryKey: ['users'] })

  const handleOpenRoleDialog = (user: User) => {
    setSelectedUser(user)
    setSelectedRoleIds(user.roles?.map(r => r.id) || [])
    setRoleDialogOpen(true)
  }

  const setRolesMutation = useMutation({
    mutationFn: ({ userId, roleIds }: { userId: string; roleIds: number[] }) =>
      userApi.setUserRoles(userId, roleIds),
    onSuccess: () => {
      toast.success(t('user.toast.roleSetSuccess'))
      setRoleDialogOpen(false)
      invalidateUsers()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('user.toast.setRoleError'))),
  })

  const statusMutation = useMutation({
    mutationFn: ({ userId, status }: { userId: string; status: string }) =>
      userApi.updateUser(userId, { status }),
    onSuccess: () => {
      toast.success(t('user.toast.statusUpdateSuccess'))
      invalidateUsers()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('user.toast.updateStatusError'))),
  })

  const invitationMutation = useMutation({
    mutationFn: async ({ user }: { user: Pick<User, 'id' | 'name'> }) => {
      const res = await userApi.createInvitation(user.id)
      if (!res.success) throw new Error('invitation')
      return { name: user.name, url: absoluteLink(res.data), expires_at: res.data.expires_at }
    },
    onSuccess: (link) => setIssuedLink(link),
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('user.toast.invitationError'))),
  })

  const createMutation = useMutation({
    mutationFn: async (data: { username: string; name: string; employee_id?: number }) => {
      const res = await userApi.createUser(data)
      if (!res.success) throw new Error('create')
      return res.data
    },
    onSuccess: (created) => {
      toast.success(t('user.toast.createSuccess'))
      setCreateDialogOpen(false)
      setNewUserForm({ username: '', name: '' })
      invalidateUsers()
      // The account is unusable until activated, so go straight to its link.
      invitationMutation.mutate({ user: created })
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('user.toast.createError'))),
  })

  const handleCreateUser = () => {
    if (!newUserForm.username || !newUserForm.name) {
      toast.error(t('common.toast.fillRequired')); return
    }
    createMutation.mutate(newUserForm)
  }

  const handleOpenEditDialog = useCallback((user: User) => {
    setEditUserForm({
      id: user.id,
      name: user.name,
      employee_id: user.employee?.id ?? user.employee_id ?? null,
    })
    setEditDialogOpen(true)
  }, [])

  const updateMutation = useMutation({
    mutationFn: ({ id, ...data }: { id: string } & Partial<Record<string, unknown>>) =>
      userApi.updateUser(id, data),
    onSuccess: () => {
      toast.success(t('user.toast.updateSuccess'))
      setEditDialogOpen(false)
      invalidateUsers()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('user.toast.updateError'))),
  })

  const handleEditUser = () => {
    if (!editUserForm.name) { toast.error(t('user.toast.nameRequired')); return }
    updateMutation.mutate({
      id: editUserForm.id,
      name: editUserForm.name,
      employee_id: editUserForm.employee_id ?? 0,
    })
  }

  const handleOpenDeleteDialog = (user: User) => { setUserToDelete(user); setDeleteDialogOpen(true) }

  const deleteMutation = useMutation({
    mutationFn: (id: string) => userApi.deleteUser(id),
    onSuccess: () => {
      toast.success(t('user.toast.deleteSuccess'))
      setDeleteDialogOpen(false)
      setUserToDelete(null)
      invalidateUsers()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('user.toast.deleteError'))),
  })

  const handleDeleteUser = () => {
    if (!userToDelete) return
    deleteMutation.mutate(userToDelete.id)
  }

  const handleOpenDetailDialog = useCallback((user: User) => {
    setDetailDialogOpen(true)
    setUserDetailId(user.id)
  }, [])

  const detail = userDetailData?.data ?? null

  const columns: GridColDef[] = useMemo(() => [
    { field: 'username', headerName: t('user.field.username'), width: 140 },
    { field: 'name', headerName: t('common.label.name'), width: 120 },
    {
      field: 'auth_type', headerName: t('user.field.authType'), width: 100,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Chip label={params.value === 'local' ? t('user.authType.local') : t('user.authType.wecom')} size="small" color={params.value === 'local' ? 'primary' : 'secondary'} />
        </Box>
      ),
    },
    {
      // 0 = not activated yet (or only on WeCom); 1 = works, but one lost device locks
      // the person out; 2+ = has a spare.
      field: 'passkey_count', headerName: t('user.field.passkeys'), width: 110, sortable: false,
      renderCell: (params) => {
        const n = (params.value as number | undefined) ?? 0
        return (
          <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
            <Tooltip title={t(n === 0 ? 'user.passkeys.none' : n === 1 ? 'user.passkeys.one' : 'user.passkeys.many')}>
              <Chip label={n} size="small" variant={n === 0 ? 'outlined' : 'filled'} color={n === 0 ? 'default' : n === 1 ? 'warning' : 'success'} />
            </Tooltip>
          </Box>
        )
      },
    },
    {
      field: 'roles', headerName: t('user.field.roles'), flex: 1.5, minWidth: 160, sortable: false,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', height: '100%', gap: 0.5, py: 0.5 }}>
          {params.value?.map((r: Role) => <Chip key={r.id} label={r.name} size="small" color="primary" variant="outlined" />)}
          {(!params.value || params.value.length === 0) && <Chip label={t('user.role.unassigned')} size="small" color="default" />}
        </Box>
      ),
    },
    {
      field: 'status', headerName: t('common.label.status'), width: 90,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Chip
            label={params.value === 'active' ? t('user.status.active') : params.value === 'inactive' ? t('user.status.inactive') : t('user.status.suspended')}
            color={params.value === 'active' ? 'success' : 'error'} size="small"
          />
        </Box>
      ),
    },
    {
      field: 'employee',
      headerName: t('user.field.linkedEmployee'),
      flex: 1,
      minWidth: 120,
      sortable: false,
      valueGetter: (_, row) => row.employee?.name || row.employee_name || '-',
    },
    {
      field: 'created_at', headerName: t('user.field.createdAt'), width: 148,
      valueGetter: (_, row) => new Date(row.created_at).toLocaleString(),
    },
    {
      field: 'last_login_at', headerName: t('user.field.lastLogin'), width: 148,
      valueGetter: (_, row) => row.last_login_at ? new Date(row.last_login_at).toLocaleString() : '-',
    },
    ...(isAdmin ? [{
      field: 'actions', headerName: t('common.label.actions'), width: 80, sortable: false,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Tooltip title={t('common.action.edit')}>
            <IconButton size="small" onClick={() => handleOpenEditDialog(params.row)}><EditIcon fontSize="small" /></IconButton>
          </Tooltip>
          <IconButton size="small" onClick={(e) => { setRowMenuAnchor(e.currentTarget); setRowMenuUser(params.row) }}>
            <MoreVertIcon fontSize="small" />
          </IconButton>
        </Box>
      ),
    } satisfies GridColDef] : []),
  ], [t, isAdmin, handleOpenEditDialog])

  const refresh = () => queryClient.invalidateQueries({ queryKey: ['users'] })

  const toolbar = embedded ? (
    <PageToolbar
      filters={
        <>
          <TextField
            size="small" placeholder={t('user.filter.search')} value={search}
            onChange={(e) => { setSearch(e.target.value); setPaginationModel(m => ({ ...m, page: 0 })) }}
            sx={{ width: 180 }}
          />
          <FormControl size="small" sx={{ width: 110 }}>
            <InputLabel>{t('common.label.status')}</InputLabel>
            <Select value={statusFilter} label={t('common.label.status')} onChange={(e) => { setStatusFilter(e.target.value); setPaginationModel(m => ({ ...m, page: 0 })) }}>
              <MenuItem value="">{t('common.option.all')}</MenuItem>
              <MenuItem value="active">{t('user.status.active')}</MenuItem>
              <MenuItem value="inactive">{t('user.status.inactive')}</MenuItem>
              <MenuItem value="suspended">{t('user.status.suspended')}</MenuItem>
            </Select>
          </FormControl>
        </>
      }
      actions={
        <>
          <Tooltip title={t('common.action.refresh')}>
            <span>
              <IconButton size="small" onClick={refresh} disabled={loading} aria-label={t('common.action.refresh')}>
                <RefreshIcon fontSize="small" />
              </IconButton>
            </span>
          </Tooltip>
          {isAdmin && <Button variant="contained" startIcon={<AddIcon />} onClick={() => setCreateDialogOpen(true)}>{t('user.action.create')}</Button>}
        </>
      }
    />
  ) : null

  return (
    <>
      {embedded ? (
        <Box sx={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0, height: '100%' }}>
          {toolbar}
          <Card sx={{ border: 'none', boxShadow: 'none', flex: 1, minHeight: 360, display: 'flex', flexDirection: 'column' }}>
            <Box sx={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column' }}>
              <DataTable
                rows={users}
                columns={columns}
                getRowId={(row) => row.id}
                onRowClick={({ row }) => handleOpenDetailDialog(row as User)}
                rowCount={total}
                paginationMode="server"
                paginationModel={paginationModel}
                onPaginationModelChange={(pm) => setPaginationModel(pm)}
                sortingMode="server"
                sortModel={sortModel}
                onSortModelChange={(model) => { setSortModel(model); setPaginationModel(m => ({ ...m, page: 0 })) }}
                pageSizeOptions={PAGE_SIZE_OPTIONS}
                loading={loading}
              />
            </Box>
          </Card>
        </Box>
      ) : (
        <ListPageShell
          actions={
            <>
              <Tooltip title={t('common.action.refresh')}>
                <span>
                  <IconButton size="small" onClick={refresh} disabled={loading} aria-label={t('common.action.refresh')}>
                    <RefreshIcon fontSize="small" />
                  </IconButton>
                </span>
              </Tooltip>
              {isAdmin && <Button variant="contained" startIcon={<AddIcon />} onClick={() => setCreateDialogOpen(true)}>{t('user.action.create')}</Button>}
            </>
          }
          filters={
            <>
              <TextField
                size="small" placeholder={t('user.filter.search')} value={search}
                onChange={(e) => { setSearch(e.target.value); setPaginationModel(m => ({ ...m, page: 0 })) }}
                sx={{ width: 180 }}
              />
              <FormControl size="small" sx={{ width: 110 }}>
                <InputLabel>{t('common.label.status')}</InputLabel>
                <Select value={statusFilter} label={t('common.label.status')} onChange={(e) => { setStatusFilter(e.target.value); setPaginationModel(m => ({ ...m, page: 0 })) }}>
                  <MenuItem value="">{t('common.option.all')}</MenuItem>
                  <MenuItem value="active">{t('user.status.active')}</MenuItem>
                  <MenuItem value="inactive">{t('user.status.inactive')}</MenuItem>
                  <MenuItem value="suspended">{t('user.status.suspended')}</MenuItem>
                </Select>
              </FormControl>
            </>
          }
        >
          <DataTable
            rows={users}
            columns={columns}
            getRowId={(row) => row.id}
            onRowClick={({ row }) => handleOpenDetailDialog(row as User)}
            rowCount={total}
            paginationMode="server"
            paginationModel={paginationModel}
            onPaginationModelChange={(pm) => setPaginationModel(pm)}
            sortingMode="server"
            sortModel={sortModel}
            onSortModelChange={(model) => { setSortModel(model); setPaginationModel(m => ({ ...m, page: 0 })) }}
            pageSizeOptions={PAGE_SIZE_OPTIONS}
            loading={loading}
          />
        </ListPageShell>
      )}

      <Dialog open={createDialogOpen} onClose={() => setCreateDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle sx={{ display: 'flex', alignItems: 'center' }}>
          {t('user.dialog.createTitle')}
          <InfoHint title={t('user.dialog.passwordlessHint')} />
        </DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 2, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <TextField label={`${t('user.field.username')} *`} value={newUserForm.username} onChange={(e) => setNewUserForm({ ...newUserForm, username: e.target.value })} fullWidth helperText={t('user.field.usernameHelper')} />
            <TextField label={`${t('common.label.name')} *`} value={newUserForm.name} onChange={(e) => setNewUserForm({ ...newUserForm, name: e.target.value })} fullWidth />
            <Autocomplete
              options={employeeOptions}
              getOptionLabel={(opt) => `${opt.name}${opt.employee_no ? ` (${opt.employee_no})` : ''}${opt.department_name ? ` · ${opt.department_name}` : ''}`}
              value={employeeOptions.find((opt) => opt.id === newUserForm.employee_id) ?? null}
              onChange={(_, val) => setNewUserForm({ ...newUserForm, employee_id: val?.id, name: newUserForm.name || val?.name || '' })}
              renderInput={(params) => <TextField {...params} label={t('user.field.linkedEmployee')} />}
            />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setCreateDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleCreateUser}>{t('common.action.create')}</Button>
        </DialogActions>
      </Dialog>

      <Dialog open={roleDialogOpen} onClose={() => setRoleDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('user.dialog.setRoleTitle', { name: selectedUser?.name })}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 2 }}>
            <FormControl fullWidth>
              <InputLabel>{t('user.field.selectRole')}</InputLabel>
              <Select
                multiple value={selectedRoleIds} label={t('user.field.selectRole')}
                onChange={(e) => setSelectedRoleIds(e.target.value as number[])}
                renderValue={(selected) => (
                  <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
                    {selected.map((id) => { const role = roles.find((r) => r.id === id); return role ? <Chip key={id} label={role.name} size="small" /> : null })}
                  </Box>
                )}
              >
                {roles.map((role) => (
                  <MenuItem key={role.id} value={role.id}>
                    <Box>
                      <Typography>{role.name}</Typography>
                      <Typography variant="caption" color="text.secondary">{role.description}</Typography>
                    </Box>
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setRoleDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={() => selectedUser && setRolesMutation.mutate({ userId: selectedUser.id, roleIds: selectedRoleIds })}>{t('common.action.save')}</Button>
        </DialogActions>
      </Dialog>

      <Dialog open={editDialogOpen} onClose={() => setEditDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('user.dialog.editTitle')}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 2, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <TextField label={t('user.field.id')} value={editUserForm.id} fullWidth disabled />
            <TextField label={`${t('common.label.name')} *`} value={editUserForm.name} onChange={(e) => setEditUserForm({ ...editUserForm, name: e.target.value })} fullWidth />
            <Autocomplete
              options={employeeOptions}
              getOptionLabel={(opt) => `${opt.name}${opt.employee_no ? ` (${opt.employee_no})` : ''}${opt.department_name ? ` · ${opt.department_name}` : ''}`}
              value={employeeOptions.find((opt) => opt.id === editUserForm.employee_id) ?? null}
              onChange={(_, val) => setEditUserForm({ ...editUserForm, employee_id: val ? val.id : null })}
              renderInput={(params) => <TextField {...params} label={t('user.field.linkedEmployee')} />}
            />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setEditDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleEditUser}>{t('common.action.save')}</Button>
        </DialogActions>
      </Dialog>

      <Dialog open={deleteDialogOpen} onClose={() => setDeleteDialogOpen(false)} maxWidth="xs">
        <DialogTitle>{t('common.dialog.confirmDelete')}</DialogTitle>
        <DialogContent>
          <Alert severity="warning">{t('user.dialog.deleteConfirm', { name: userToDelete?.name })}</Alert>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDeleteDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" color="error" onClick={handleDeleteUser}>{t('common.action.delete')}</Button>
        </DialogActions>
      </Dialog>

      <Dialog open={detailDialogOpen} onClose={() => { setDetailDialogOpen(false); setUserDetailId(null) }} maxWidth="sm" fullWidth>
        <DialogTitle>{t('user.dialog.detailTitle')}</DialogTitle>
        <DialogContent>
          {detailLoading ? (
            <Box sx={{ display: 'flex', justifyContent: 'center', p: 3 }}><Typography>{t('common.message.loading')}</Typography></Box>
          ) : detail ? (
            <Box sx={{ pt: 2, display: 'flex', flexDirection: 'column', gap: 2 }}>
              {[
                [t('user.field.username'), detail.username || '-'],
                [t('common.label.name'), detail.name],
                [t('user.field.linkedEmployee'), detail.employee?.name || detail.employee_name || '-'],
                [t('user.field.createdAt'), new Date(detail.created_at).toLocaleString()],
                [t('user.field.lastLogin'), detail.last_login_at ? new Date(detail.last_login_at).toLocaleString() : '-'],
              ].map(([label, value]) => (
                <Box key={label as string} sx={{ display: 'flex', gap: 2 }}>
                  <Typography sx={{ width: 100, flexShrink: 0 }} color="text.secondary">{label}:</Typography>
                  <Typography>{value as string}</Typography>
                </Box>
              ))}
              <Box sx={{ display: 'flex', gap: 2 }}>
                <Typography sx={{ width: 100, flexShrink: 0 }} color="text.secondary">{t('user.field.authType')}:</Typography>
                <Chip label={detail.auth_type === 'local' ? t('user.authType.local') : t('user.authType.wecom')} size="small" color={detail.auth_type === 'local' ? 'primary' : 'secondary'} />
              </Box>
              <Box sx={{ display: 'flex', gap: 2 }}>
                <Typography sx={{ width: 100, flexShrink: 0 }} color="text.secondary">{t('common.label.status')}:</Typography>
                <Chip label={detail.status === 'active' ? t('user.status.active') : detail.status === 'inactive' ? t('user.status.inactive') : t('user.status.suspended')} color={detail.status === 'active' ? 'success' : 'error'} size="small" />
              </Box>
              <Box sx={{ display: 'flex', gap: 2 }}>
                <Typography sx={{ width: 100, flexShrink: 0 }} color="text.secondary">{t('user.field.roles')}:</Typography>
                <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
                  {detail.roles?.map((r) => <Chip key={r.id} label={r.name} size="small" color="primary" variant="outlined" />)}
                  {(!detail.roles || detail.roles.length === 0) && <Typography color="text.secondary">{t('user.role.unassigned')}</Typography>}
                </Box>
              </Box>
            </Box>
          ) : null}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => { setDetailDialogOpen(false); setUserDetailId(null) }}>{t('common.action.close')}</Button>
        </DialogActions>
      </Dialog>

      <Dialog open={Boolean(issuedLink)} onClose={() => setIssuedLink(null)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('user.dialog.linkTitle', { name: issuedLink?.name })}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <Alert severity="warning">{t('user.dialog.linkOnce')}</Alert>
            <TextField
              value={issuedLink?.url ?? ''} fullWidth multiline minRows={2}
              slotProps={{ input: { readOnly: true } }}
              onFocus={(e) => e.target.select()}
            />
            <Typography variant="caption" color="text.secondary">
              {t('user.dialog.linkExpires', { when: issuedLink ? new Date(issuedLink.expires_at).toLocaleString() : '' })}
            </Typography>
          </Box>
        </DialogContent>
        <DialogActions>
          <Button startIcon={<CopyIcon />} onClick={() => {
            if (!issuedLink) return
            navigator.clipboard.writeText(issuedLink.url).then(
              () => toast.success(t('user.toast.linkCopied')),
              () => toast.error(t('user.toast.linkCopyFailed')),
            )
          }}>{t('common.action.copy')}</Button>
          <Button variant="contained" onClick={() => setIssuedLink(null)}>{t('common.action.close')}</Button>
        </DialogActions>
      </Dialog>

      <Menu anchorEl={rowMenuAnchor} open={Boolean(rowMenuAnchor)} onClose={() => { setRowMenuAnchor(null); setRowMenuUser(null) }}>
        <MenuItem onClick={() => { if (rowMenuUser) handleOpenRoleDialog(rowMenuUser); setRowMenuAnchor(null) }}>
          <ListItemIcon><RoleIcon fontSize="small" /></ListItemIcon>
          <ListItemText>{t('user.action.setRole')}</ListItemText>
        </MenuItem>
        {rowMenuUser?.status === 'active' && (
          <MenuItem onClick={() => { if (rowMenuUser) invitationMutation.mutate({ user: rowMenuUser }); setRowMenuAnchor(null) }}>
            <ListItemIcon><LinkIcon fontSize="small" /></ListItemIcon>
            <ListItemText>{t('user.action.activationLink')}</ListItemText>
          </MenuItem>
        )}
        {rowMenuUser?.status === 'active' ? (
          <MenuItem onClick={() => { if (rowMenuUser) statusMutation.mutate({ userId: rowMenuUser.id, status: 'inactive' }); setRowMenuAnchor(null) }}>
            <ListItemIcon><BlockIcon fontSize="small" color="warning" /></ListItemIcon>
            <ListItemText>{t('user.action.disable')}</ListItemText>
          </MenuItem>
        ) : (
          <MenuItem onClick={() => { if (rowMenuUser) statusMutation.mutate({ userId: rowMenuUser.id, status: 'active' }); setRowMenuAnchor(null) }}>
            <ListItemIcon><EnableIcon fontSize="small" color="success" /></ListItemIcon>
            <ListItemText>{t('user.action.enable')}</ListItemText>
          </MenuItem>
        )}
        <MenuItem onClick={() => { if (rowMenuUser) handleOpenDeleteDialog(rowMenuUser); setRowMenuAnchor(null) }} sx={{ color: 'error.main' }}>
          <ListItemIcon><DeleteIcon fontSize="small" color="error" /></ListItemIcon>
          <ListItemText>{t('common.action.delete')}</ListItemText>
        </MenuItem>
      </Menu>
    </>
  )
}
