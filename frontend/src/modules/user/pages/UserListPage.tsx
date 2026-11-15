import { useState, useMemo, useCallback } from 'react'
import { useQuery, useMutation, useQueryClient, keepPreviousData } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Alert, Button, Dropdown, Form, Input, Modal, Select, Tag, Tooltip, type MenuProps } from 'antd'
import {
  PlusOutlined as AddIcon,
  ReloadOutlined as RefreshIcon,
  EditOutlined as EditIcon,
  DeleteOutlined as DeleteIcon,
  SafetyCertificateOutlined as RoleIcon,
  MoreOutlined as MoreVertIcon,
  StopOutlined as BlockIcon,
  CheckCircleOutlined as EnableIcon,
  LinkOutlined as LinkIcon,
  CopyOutlined as CopyIcon,
} from '@ant-design/icons'
import type { ColumnDef, SortModel } from '@/components/table/types'
import { userApi, type User, type Role } from '../api'
import { employeeApi, type EmployeeOption } from '@/modules/employee/api'
import { useToast, DataTable, ListPageShell, InfoHint, DEFAULT_PAGE_SIZE } from '@/components'
import { FilterBar } from '@/components/antd/FilterBar'
import { FilterInput, FilterSelect } from '@/components/antd/FilterControls'
import { apiErrorMessage } from '@/utils/apiError'
import { useAuthStore } from '@/store/authStore'
import { useDebouncedValue } from '@/hooks/useDebouncedValue'
import { sortParams } from '@/utils/tableSort'
import { Box, Field, Loading, Text } from '@/ui'
import palette from '@/theme/palette'

// The server answers with a full link when it knows the public address and with the
// path otherwise; either way the admin gets something that opens in a browser.
function absoluteLink(link: { url: string; path: string }): string {
  return /^https?:\/\//.test(link.url) ? link.url : `${window.location.origin}${link.path}`
}

// What the employee picker calls an employee: name, employee number and department.
function employeeLabel(opt: EmployeeOption): string {
  return `${opt.name}${opt.employee_no ? ` (${opt.employee_no})` : ''}${opt.department_name ? ` · ${opt.department_name}` : ''}`
}

const DIALOG_FIELDS = { pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }
// The fields are spaced by the dialog's own gap, so a form item brings no margin of its own.
const NO_ITEM_MARGIN = { marginBottom: 0 }

// The new account: who they are, and the person record they are, if any.
interface CreateUserValues {
  username: string
  name: string
  employee_id?: number
}

// The account being edited: the name and the person record it belongs to are what can change.
interface EditUserValues {
  name: string
  employee_id: number | null
}

const EMPTY_CREATE_USER: CreateUserValues = { username: '', name: '' }
const EMPTY_EDIT_USER: EditUserValues = { name: '', employee_id: null }

export function UserListPage({ embedded = false }: { embedded?: boolean }) {
  const [search, setSearch] = useState('')
  const debouncedSearch = useDebouncedValue(search)
  const [statusFilter, setStatusFilter] = useState('')
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: DEFAULT_PAGE_SIZE })
  const [sortModel, setSortModel] = useState<SortModel>([])

  // Role assignment dialog
  const [roleDialogOpen, setRoleDialogOpen] = useState(false)
  const [selectedUser, setSelectedUser] = useState<User | null>(null)
  const [selectedRoleIds, setSelectedRoleIds] = useState<number[]>([])

  // Create user dialog. A new account has no password: its owner activates it with a
  // one-time link and signs in with a Passkey, so the form only asks who they are.
  // The fields live in the form: it holds the values and marks what is empty, and hands over only a filled account.
  const [createForm] = Form.useForm<CreateUserValues>()
  const [createDialogOpen, setCreateDialogOpen] = useState(false)

  // The activation link just issued. It is shown once (the server keeps only a hash),
  // so the dialog stays until the admin has copied it.
  const [issuedLink, setIssuedLink] = useState<{ name: string; url: string; expires_at: string } | null>(null)

  // Edit user dialog: the name and the person record live in the form, the id is what the account already is.
  const [editForm] = Form.useForm<EditUserValues>()
  const [editDialogOpen, setEditDialogOpen] = useState(false)
  const [editUserId, setEditUserId] = useState('')

  // Delete user dialog
  const [deleteDialogOpen, setDeleteDialogOpen] = useState(false)
  const [userToDelete, setUserToDelete] = useState<User | null>(null)

  // User detail dialog
  const [detailDialogOpen, setDetailDialogOpen] = useState(false)
  const [userDetailId, setUserDetailId] = useState<string | null>(null)

  const [rowMenuOpen, setRowMenuOpen] = useState(false)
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
      createForm.resetFields()
      invalidateUsers()
      // The account is unusable until activated, so go straight to its link.
      invitationMutation.mutate({ user: created })
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('user.toast.createError'))),
  })

  const handleCreateUser = (values: CreateUserValues) => {
    createMutation.mutate({ username: values.username, name: values.name, employee_id: values.employee_id })
  }

  const handleOpenEditDialog = useCallback((user: User) => {
    setEditUserId(user.id)
    // The dialog always starts at the account it edits: what was typed for another one, and what it said was missing,
    // both go.
    editForm.resetFields()
    editForm.setFieldsValue({
      name: user.name,
      employee_id: user.employee?.id ?? user.employee_id ?? null,
    })
    setEditDialogOpen(true)
  }, [editForm])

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

  const handleEditUser = (values: EditUserValues) => {
    updateMutation.mutate({
      id: editUserId,
      name: values.name,
      employee_id: values.employee_id ?? 0,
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

  // The employee picker of both user forms: one employee, picked from the list, shown by its label.
  const employeeSelectOptions = employeeOptions.map((opt) => ({ value: opt.id, label: employeeLabel(opt) }))

  // The ⋮ menu of a row: what can be done to that person.
  const rowMenuItems: NonNullable<MenuProps['items']> = [
    { key: 'roles', icon: <RoleIcon aria-hidden />, label: t('user.action.setRole') },
    ...(rowMenuUser?.status === 'active'
      ? [{ key: 'link', icon: <LinkIcon aria-hidden />, label: t('user.action.activationLink') }]
      : []),
    rowMenuUser?.status === 'active'
      ? { key: 'disable', icon: <BlockIcon aria-hidden style={{ color: palette.warning.main }} />, label: t('user.action.disable') }
      : { key: 'enable', icon: <EnableIcon aria-hidden style={{ color: palette.success.main }} />, label: t('user.action.enable') },
    { key: 'delete', danger: true, icon: <DeleteIcon aria-hidden style={{ color: palette.error.main }} />, label: t('common.action.delete') },
  ]

  const handleRowMenuClick = ({ key }: { key: string }) => {
    const user = rowMenuUser
    setRowMenuOpen(false)
    if (!user) return
    if (key === 'roles') handleOpenRoleDialog(user)
    else if (key === 'link') invitationMutation.mutate({ user })
    else if (key === 'disable') statusMutation.mutate({ userId: user.id, status: 'inactive' })
    else if (key === 'enable') statusMutation.mutate({ userId: user.id, status: 'active' })
    else if (key === 'delete') handleOpenDeleteDialog(user)
  }

  const columns: ColumnDef[] = useMemo(() => [
    { field: 'username', headerName: t('user.field.username'), width: 140 },
    { field: 'name', headerName: t('common.label.name'), width: 120 },
    {
      field: 'auth_type', headerName: t('user.field.authType'), width: 100,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Tag color={params.value === 'local' ? 'blue' : 'purple'}>
            {params.value === 'local' ? t('user.authType.local') : t('user.authType.wecom')}
          </Tag>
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
              <Tag variant={n === 0 ? 'outlined' : 'filled'} color={n === 0 ? 'default' : n === 1 ? 'warning' : 'success'}>{n}</Tag>
            </Tooltip>
          </Box>
        )
      },
    },
    {
      field: 'roles', headerName: t('user.field.roles'), flex: 1.5, minWidth: 160, sortable: false,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', height: '100%', gap: 0.5, py: 0.5 }}>
          {params.value?.map((r: Role) => <Tag key={r.id} color="blue" variant="outlined">{r.name}</Tag>)}
          {(!params.value || params.value.length === 0) && <Tag color="default">{t('user.role.unassigned')}</Tag>}
        </Box>
      ),
    },
    {
      field: 'status', headerName: t('common.label.status'), width: 90,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Tag color={params.value === 'active' ? 'success' : 'error'}>
            {params.value === 'active' ? t('user.status.active') : params.value === 'inactive' ? t('user.status.inactive') : t('user.status.suspended')}
          </Tag>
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
            <Button
              type="text"
              size="small"
              aria-label={t('common.action.edit')}
              icon={<EditIcon aria-hidden />}
              onClick={() => handleOpenEditDialog(params.row)}
            />
          </Tooltip>
          <Dropdown
            trigger={['click']}
            open={rowMenuOpen}
            onOpenChange={(open) => { setRowMenuOpen(open); if (!open) setRowMenuUser(null) }}
            menu={{ items: rowMenuItems, onClick: handleRowMenuClick }}
          >
            <Button
              type="text"
              size="small"
              icon={<MoreVertIcon aria-hidden />}
              aria-label={t('common.label.actions')}
              aria-haspopup="menu"
              aria-expanded={rowMenuOpen || undefined}
              onClick={() => setRowMenuUser(params.row)}
            />
          </Dropdown>
        </Box>
      ),
    } satisfies ColumnDef] : []),
    // the row menu follows the row it was opened from, so the columns are rebuilt when it moves
    // eslint-disable-next-line react-hooks/exhaustive-deps
  ], [t, isAdmin, handleOpenEditDialog, rowMenuOpen, rowMenuUser])

  const refresh = () => queryClient.invalidateQueries({ queryKey: ['users'] })

  const createButton = isAdmin && (
    <Button type="primary" icon={<AddIcon aria-hidden />} onClick={() => setCreateDialogOpen(true)}>{t('user.action.create')}</Button>
  )

  const refreshButton = (
    <Tooltip title={t('common.action.refresh')}>
      <span>
        <Button
          type="text"
          size="small"
          onClick={refresh}
          disabled={loading}
          aria-label={t('common.action.refresh')}
          icon={<RefreshIcon aria-hidden />}
        />
      </span>
    </Tooltip>
  )

  const toolbar = embedded ? (
    <FilterBar
      filters={
        <>
          <FilterInput
            size="small" label={t('user.filter.search')} value={search}
            onChange={(e) => { setSearch(e.target.value); setPaginationModel(m => ({ ...m, page: 0 })) }}
            style={{ width: 180 }}
          />
          <FilterSelect
            size="small"
            label={t('common.label.status')}
            value={statusFilter}
            onChange={(next: string) => { setStatusFilter(next); setPaginationModel(m => ({ ...m, page: 0 })) }}
            style={{ width: 110 }}
            options={[
              { value: '', label: t('common.option.all') },
              { value: 'active', label: t('user.status.active') },
              { value: 'inactive', label: t('user.status.inactive') },
              { value: 'suspended', label: t('user.status.suspended') },
            ]}
          />
        </>
      }
      actions={
        <>
          {refreshButton}
          {createButton}
        </>
      }
    />
  ) : null

  return (
    <>
      {embedded ? (
        <Box sx={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0, height: '100%' }}>
          {toolbar}
          <Box sx={{ flex: 1, minHeight: 360, display: 'flex', flexDirection: 'column' }}>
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
              loading={loading}
            />
          </Box>
        </Box>
      ) : (
        <ListPageShell
          actions={
            <>
              {refreshButton}
              {createButton}
            </>
          }
          filters={
            <>
              <FilterInput
                size="small" label={t('user.filter.search')} value={search}
                onChange={(e) => { setSearch(e.target.value); setPaginationModel(m => ({ ...m, page: 0 })) }}
                style={{ width: 180 }}
              />
              <FilterSelect
                size="small"
                label={t('common.label.status')}
                value={statusFilter}
                onChange={(next: string) => { setStatusFilter(next); setPaginationModel(m => ({ ...m, page: 0 })) }}
                style={{ width: 110 }}
                options={[
                  { value: '', label: t('common.option.all') },
                  { value: 'active', label: t('user.status.active') },
                  { value: 'inactive', label: t('user.status.inactive') },
                  { value: 'suspended', label: t('user.status.suspended') },
                ]}
              />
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
            loading={loading}
          />
        </ListPageShell>
      )}

      <Modal
        open={createDialogOpen}
        width={480}
        onCancel={() => setCreateDialogOpen(false)}
        title={
          <Box sx={{ display: 'flex', alignItems: 'center' }}>
            {t('user.dialog.createTitle')}
            <InfoHint title={t('user.dialog.passwordlessHint')} />
          </Box>
        }
        footer={[
          <Button key="cancel" onClick={() => setCreateDialogOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" onClick={() => createForm.submit()}>{t('common.action.create')}</Button>,
        ]}
      >
        <Form form={createForm} layout="vertical" onFinish={handleCreateUser} initialValues={EMPTY_CREATE_USER}>
          <Box sx={DIALOG_FIELDS}>
            <Form.Item
              name="username"
              label={t('user.field.username')}
              extra={t('user.field.usernameHelper')}
              style={NO_ITEM_MARGIN}
              rules={[{ required: true, message: t('common.toast.fillRequired') }]}
            >
              <Input />
            </Form.Item>
            <Form.Item
              name="name"
              label={t('common.label.name')}
              style={NO_ITEM_MARGIN}
              rules={[{ required: true, message: t('common.toast.fillRequired') }]}
            >
              <Input />
            </Form.Item>
            <Form.Item name="employee_id" label={t('user.field.linkedEmployee')} style={NO_ITEM_MARGIN}>
              <Select
                showSearch
                allowClear
                optionFilterProp="label"
                options={employeeSelectOptions}
                // Picking an employee also fills the name, as long as it was still empty.
                onChange={(id: number | undefined) => {
                  const picked = employeeOptions.find((opt) => opt.id === id)
                  if (!createForm.getFieldValue('name')) createForm.setFieldValue('name', picked?.name ?? '')
                }}
              />
            </Form.Item>
          </Box>
        </Form>
      </Modal>

      <Modal
        open={roleDialogOpen}
        width={480}
        title={t('user.dialog.setRoleTitle', { name: selectedUser?.name })}
        onCancel={() => setRoleDialogOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setRoleDialogOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button
            key="ok"
            type="primary"
            onClick={() => selectedUser && setRolesMutation.mutate({ userId: selectedUser.id, roleIds: selectedRoleIds })}
          >
            {t('common.action.save')}
          </Button>,
        ]}
      >
        <Box sx={{ pt: 1 }}>
          <Field label={t('user.field.selectRole')}>
            <Select
              mode="multiple"
              value={selectedRoleIds}
              onChange={(ids: number[]) => setSelectedRoleIds(ids)}
              options={roles.map((role) => ({ value: role.id, label: role.name, description: role.description }))}
              optionRender={(option) => (
                <Box>
                  <Text>{option.data.label as string}</Text>
                  <Text variant="caption" color="text.secondary">{option.data.description as string}</Text>
                </Box>
              )}
            />
          </Field>
        </Box>
      </Modal>

      <Modal
        open={editDialogOpen}
        width={480}
        title={t('user.dialog.editTitle')}
        onCancel={() => setEditDialogOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setEditDialogOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" onClick={() => editForm.submit()}>{t('common.action.save')}</Button>,
        ]}
      >
        <Form form={editForm} layout="vertical" onFinish={handleEditUser} initialValues={EMPTY_EDIT_USER}>
          <Box sx={DIALOG_FIELDS}>
            {/* The id is what the account already is: it is shown, never asked for again. */}
            <Field label={t('user.field.id')}>
              <Input value={editUserId} disabled />
            </Field>
            <Form.Item
              name="name"
              label={t('common.label.name')}
              style={NO_ITEM_MARGIN}
              rules={[{ required: true, message: t('user.toast.nameRequired') }]}
            >
              <Input />
            </Form.Item>
            <Form.Item name="employee_id" label={t('user.field.linkedEmployee')} style={NO_ITEM_MARGIN}>
              <Select showSearch allowClear optionFilterProp="label" options={employeeSelectOptions} />
            </Form.Item>
          </Box>
        </Form>
      </Modal>

      <Modal
        open={deleteDialogOpen}
        width={360}
        title={t('common.dialog.confirmDelete')}
        onCancel={() => setDeleteDialogOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setDeleteDialogOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" danger onClick={handleDeleteUser}>{t('common.action.delete')}</Button>,
        ]}
      >
        <Alert type="warning" showIcon title={t('user.dialog.deleteConfirm', { name: userToDelete?.name })} />
      </Modal>

      <Modal
        open={detailDialogOpen}
        width={480}
        title={t('user.dialog.detailTitle')}
        onCancel={() => { setDetailDialogOpen(false); setUserDetailId(null) }}
        footer={[
          <Button key="close" onClick={() => { setDetailDialogOpen(false); setUserDetailId(null) }}>{t('common.action.close')}</Button>,
        ]}
      >
        {detailLoading ? (
          <Box sx={{ display: 'flex', justifyContent: 'center', p: 3 }}><Loading size="small" /></Box>
        ) : detail ? (
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            {[
              [t('user.field.username'), detail.username || '-'],
              [t('common.label.name'), detail.name],
              [t('user.field.linkedEmployee'), detail.employee?.name || detail.employee_name || '-'],
              [t('user.field.createdAt'), new Date(detail.created_at).toLocaleString()],
              [t('user.field.lastLogin'), detail.last_login_at ? new Date(detail.last_login_at).toLocaleString() : '-'],
            ].map(([label, value]) => (
              <Box key={label as string} sx={{ display: 'flex', gap: 2 }}>
                <Text sx={{ width: 100, flexShrink: 0 }} color="text.secondary">{label}:</Text>
                <Text>{value as string}</Text>
              </Box>
            ))}
            <Box sx={{ display: 'flex', gap: 2 }}>
              <Text sx={{ width: 100, flexShrink: 0 }} color="text.secondary">{t('user.field.authType')}:</Text>
              <Tag color={detail.auth_type === 'local' ? 'blue' : 'purple'}>
                {detail.auth_type === 'local' ? t('user.authType.local') : t('user.authType.wecom')}
              </Tag>
            </Box>
            <Box sx={{ display: 'flex', gap: 2 }}>
              <Text sx={{ width: 100, flexShrink: 0 }} color="text.secondary">{t('common.label.status')}:</Text>
              <Tag color={detail.status === 'active' ? 'success' : 'error'}>
                {detail.status === 'active' ? t('user.status.active') : detail.status === 'inactive' ? t('user.status.inactive') : t('user.status.suspended')}
              </Tag>
            </Box>
            <Box sx={{ display: 'flex', gap: 2 }}>
              <Text sx={{ width: 100, flexShrink: 0 }} color="text.secondary">{t('user.field.roles')}:</Text>
              <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
                {detail.roles?.map((r) => <Tag key={r.id} color="blue" variant="outlined">{r.name}</Tag>)}
                {(!detail.roles || detail.roles.length === 0) && <Text color="text.secondary">{t('user.role.unassigned')}</Text>}
              </Box>
            </Box>
          </Box>
        ) : null}
      </Modal>

      <Modal
        open={Boolean(issuedLink)}
        width={480}
        title={t('user.dialog.linkTitle', { name: issuedLink?.name })}
        onCancel={() => setIssuedLink(null)}
        footer={[
          <Button
            key="copy"
            icon={<CopyIcon aria-hidden />}
            onClick={() => {
              if (!issuedLink) return
              navigator.clipboard.writeText(issuedLink.url).then(
                () => toast.success(t('user.toast.linkCopied')),
                () => toast.error(t('user.toast.linkCopyFailed')),
              )
            }}
          >
            {t('common.action.copy')}
          </Button>,
          <Button key="close" type="primary" onClick={() => setIssuedLink(null)}>{t('common.action.close')}</Button>,
        ]}
      >
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Alert type="warning" showIcon title={t('user.dialog.linkOnce')} />
          <Input.TextArea
            aria-label={t('user.dialog.linkInput')}
            value={issuedLink?.url ?? ''}
            autoSize={{ minRows: 2 }}
            readOnly
            onFocus={(e) => e.currentTarget.select()}
          />
          <Text variant="caption" color="text.secondary">
            {t('user.dialog.linkExpires', { when: issuedLink ? new Date(issuedLink.expires_at).toLocaleString() : '' })}
          </Text>
        </Box>
      </Modal>
    </>
  )
}
