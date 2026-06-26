import { useState } from 'react'
import {
  Box,
  Button,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  TextField,
  FormControl,
  InputLabel,
  Select,
  MenuItem,
  IconButton,
  Drawer,
  Typography,
  Card,
  CardContent,
  InputAdornment,
  Grid,
  Accordion,
  AccordionSummary,
  AccordionDetails,
  Autocomplete,
  Alert,
  Table,
  TableHead,
  TableRow,
  TableCell,
  TableBody,
  Chip,
} from '@mui/material'
import { Add as AddIcon, Edit as EditIcon, Delete as DeleteIcon, Search as SearchIcon, Visibility as VisibilityIcon, ExpandMore as ExpandMoreIcon, Upload as UploadIcon } from '@mui/icons-material'
import { DataGrid, GridColDef } from '@mui/x-data-grid'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { employeeApi, type Employee, type CreateEmployeeRequest, type AuditLog, BASE_LEVEL_LABELS, type BaseLevel, type ImportEmployeeRow, type ImportResult } from '../api'
import { EmployeeProjectInfo } from '../components/EmployeeProjectInfo'
import { departmentApi } from '@/modules/organization/api'
import { positionConfigApi } from '@/modules/position_config/api'
import { useToast, ConfirmDialog, StatusChip, WeComStatusChip } from '@/components'
import { usePageActions } from '@/hooks/usePageActions'

export function EmployeeListPage() {
  const [search, setSearch] = useState({ name: '', status: '', gender: '', department_id: '' })
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: 20 })
  const updateSearch = (patch: Partial<typeof search>) => {
    setSearch(s => ({ ...s, ...patch }))
    setPaginationModel(m => ({ ...m, page: 0 }))
  }
  const [modalOpen, setModalOpen] = useState(false)
  const [editingEmp, setEditingEmp] = useState<Employee | null>(null)
  const [drawerOpen, setDrawerOpen] = useState(false)
  const [selectedEmp, setSelectedEmp] = useState<Employee | null>(null)
  const [deleteConfirm, setDeleteConfirm] = useState<Employee | null>(null)

  // Import state
  const [importDialogOpen, setImportDialogOpen] = useState(false)
  const [importRows, setImportRows] = useState<ImportEmployeeRow[]>([])
  const [importWarnings, setImportWarnings] = useState<string[][]>([])
  const [importFileName, setImportFileName] = useState('')
  const [importResult, setImportResult] = useState<ImportResult | null>(null)
  const [importLoading, setImportLoading] = useState(false)
  const [pendingOverwrite, setPendingOverwrite] = useState<ImportEmployeeRow[] | null>(null)
  const [formData, setFormData] = useState({
    name: '',
    english_name: '',
    alias: '',
    employee_no: '',
    email: '',
    phone: '',
    telephone: '',
    position: '',
    gender: '',
    base_level: 'junior' as BaseLevel,
    hire_date: '',
    department_ids: [] as number[],
    primary_dept_id: '' as string,
  })
  const toast = useToast()
  const queryClient = useQueryClient()

  const { data } = useQuery({
    queryKey: ['employees', search, paginationModel],
    queryFn: () => employeeApi.list({
      ...search,
      department_id: search.department_id ? Number(search.department_id) : undefined,
      page: paginationModel.page + 1,
      page_size: paginationModel.pageSize,
    }),
  })

  const { data: deptData } = useQuery({
    queryKey: ['departments', 'tree'],
    queryFn: departmentApi.tree,
  })

  const { data: auditData } = useQuery({
    queryKey: ['audit-logs', selectedEmp?.id],
    queryFn: () => employeeApi.getAuditLogs(selectedEmp!.id, 20),
    enabled: !!selectedEmp,
  })

  // 获取岗位配置列表
  const { data: positionConfigData } = useQuery({
    queryKey: ['position-configs', 'active'],
    queryFn: () => positionConfigApi.getActive(),
  })

  const activePositions = positionConfigData?.success ? positionConfigData.data.map(p => p.name) : []

  const createMutation = useMutation({
    mutationFn: (data: CreateEmployeeRequest) => employeeApi.create(data),
    onSuccess: () => {
      toast.success('员工创建成功')
      queryClient.invalidateQueries({ queryKey: ['employees'] })
      setModalOpen(false)
      resetForm()
    },
    onError: () => toast.error('员工创建失败'),
  })

  const updateMutation = useMutation({
    mutationFn: (data: { id: number; data: any }) => employeeApi.update(data.id, data.data),
    onSuccess: () => {
      toast.success('员工更新成功')
      queryClient.invalidateQueries({ queryKey: ['employees'] })
      setModalOpen(false)
      setEditingEmp(null)
      resetForm()
    },
    onError: () => toast.error('员工更新失败'),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => employeeApi.delete(id),
    onSuccess: () => {
      toast.success('员工删除成功')
      queryClient.invalidateQueries({ queryKey: ['employees'] })
      setDeleteConfirm(null)
    },
    onError: () => toast.error('员工删除失败'),
  })

  const resetForm = () => {
    setFormData({
      name: '',
      english_name: '',
      alias: '',
      employee_no: '',
      email: '',
      phone: '',
      telephone: '',
      position: '',
      gender: '',
      base_level: 'junior',
      hire_date: '',
      department_ids: [],
      primary_dept_id: '',
    })
  }

  const handleOpenModal = async (emp?: Employee) => {
    if (emp) {
      try {
        const response = await employeeApi.get(emp.id)
        if (response.success && response.data) {
          const data = response.data
          setEditingEmp(data)
          setFormData({
            name: data.name || '',
            english_name: data.english_name || '',
            alias: data.alias || '',
            employee_no: data.employee_no || '',
            email: data.email || '',
            phone: data.phone || '',
            telephone: data.telephone || '',
            position: data.position || '',
            gender: data.gender || '',
            base_level: data.base_level || 'junior',
            hire_date: data.hire_date ? data.hire_date.substring(0, 10) : '',
            department_ids: data.departments?.map((d) => d.department_id) || [],
            primary_dept_id: String(data.departments?.find((d) => d.is_primary)?.department_id || ''),
          })
        }
      } catch {
        setEditingEmp(emp)
        resetForm()
      }
    } else {
      setEditingEmp(null)
      resetForm()
    }
    setModalOpen(true)
  }

  const handleSubmit = () => {
    if (!formData.name || (!editingEmp && !formData.employee_no)) {
      toast.error('请填写必填字段')
      return
    }
    if (editingEmp) {
      updateMutation.mutate({
        id: editingEmp.id,
        data: {
          name: formData.name,
          english_name: formData.english_name || undefined,
          alias: formData.alias || undefined,
          email: formData.email || undefined,
          phone: formData.phone || undefined,
          telephone: formData.telephone || undefined,
          position: formData.position || undefined,
          gender: formData.gender || undefined,
          base_level: formData.base_level,
          hire_date: formData.hire_date || undefined,
          department_ids: formData.department_ids,
          primary_dept_id: formData.primary_dept_id ? Number(formData.primary_dept_id) : undefined,
        },
      })
    } else {
      createMutation.mutate({
        name: formData.name,
        employee_no: formData.employee_no,
        english_name: formData.english_name || undefined,
        alias: formData.alias || undefined,
        email: formData.email || undefined,
        phone: formData.phone || undefined,
        telephone: formData.telephone || undefined,
        position: formData.position || undefined,
        gender: formData.gender || undefined,
        base_level: formData.base_level,
        hire_date: formData.hire_date || undefined,
        department_ids: formData.department_ids,
        primary_dept_id: formData.primary_dept_id ? Number(formData.primary_dept_id) : undefined,
      })
    }
  }

  const handleViewDetails = (emp: Employee) => {
    setSelectedEmp(emp)
    setDrawerOpen(true)
  }

  const handleImport = async (overwrite: boolean, rows?: ImportEmployeeRow[]) => {
    const sourceRows = rows ?? importRows
    if (!sourceRows.length) return
    setImportLoading(true)
    try {
      const res = await employeeApi.import(sourceRows, overwrite)
      if (res.success && res.data) {
        setImportResult(res.data)
        if (!overwrite && res.data.duplicates && res.data.duplicates.length > 0) {
          setPendingOverwrite(sourceRows)
        } else {
          setPendingOverwrite(null)
          setImportRows([])
          setImportFileName('')
          queryClient.invalidateQueries({ queryKey: ['employees'] })
        }
      } else {
        toast.error('导入失败')
      }
    } catch {
      toast.error('导入请求失败')
    } finally {
      setImportLoading(false)
    }
  }

  const handleCsvFile = (file: File) => {
    setImportFileName(file.name)
    setImportResult(null)
    setPendingOverwrite(null)
    const reader = new FileReader()
    reader.onload = (e) => {
      const buf = e.target?.result as ArrayBuffer
      let text = new TextDecoder('utf-8').decode(buf)
      if (text.includes('�')) text = new TextDecoder('gbk').decode(buf)
      const lines = text.split(/\r?\n/).filter(l => l.trim())
      if (lines.length < 2) { toast.error('CSV 文件为空或缺少表头'); return }
      const headers = lines[0].split(',').map(h => h.trim().toLowerCase())
      const baseLevelMap: Record<string, string> = {
        '实习': 'intern', '初级': 'junior', '中级': 'mid',
        '高级': 'senior', '资深': 'staff', '专家': 'expert',
        'intern': 'intern', 'junior': 'junior', 'mid': 'mid',
        'senior': 'senior', 'staff': 'staff', 'expert': 'expert',
      }
      const normalizeDate = (d: string) => {
        if (!d) return ''
        const m = d.match(/^(\d{4})-(\d{1,2})-(\d{1,2})$/)
        return m ? `${m[1]}-${m[2].padStart(2, '0')}-${m[3].padStart(2, '0')}` : d
      }
      const cleanText = (s: string) => s.replace(/[ ﻿​　]/g, ' ').trim()

      const rows: ImportEmployeeRow[] = []
      const warnings: string[][] = []
      for (let i = 1; i < lines.length; i++) {
        const vals = lines[i].split(',').map(v => cleanText(v))
        const get = (key: string) => vals[headers.indexOf(key)] || ''
        const deptRaw = get('department_ids') || get('部门id')
        const genderRaw = get('gender') || get('性别')
        const gender = genderRaw === '男' ? 'male' : genderRaw === '女' ? 'female' : genderRaw
        const baseLevelRaw = get('base_level') || get('等级')
        const base_level = baseLevelMap[baseLevelRaw] || baseLevelRaw
        const hire_date = normalizeDate(get('hire_date') || get('入职日期'))
        const deptIds = deptRaw ? deptRaw.split('|').map(Number).filter(Boolean) : []

        const row: ImportEmployeeRow = {
          name: cleanText(get('name') || get('姓名')),
          employee_no: cleanText(get('employee_no') || get('工号')),
          gender,
          email: get('email') || get('邮箱'),
          phone: get('phone') || get('手机'),
          position: get('position') || get('岗位'),
          base_level,
          hire_date,
          department_ids: deptIds,
        }
        if (!row.name) continue

        const rowWarnings: string[] = []
        if (!row.employee_no) rowWarnings.push('缺少工号')
        if (gender && gender !== 'male' && gender !== 'female') rowWarnings.push(`性别值"${genderRaw}"无法识别`)
        if (baseLevelRaw && !baseLevelMap[baseLevelRaw]) rowWarnings.push(`等级"${baseLevelRaw}"无法识别`)
        if (hire_date && !/^\d{4}-\d{2}-\d{2}$/.test(hire_date)) rowWarnings.push(`入职日期"${hire_date}"格式有误`)
        const invalidDepts = deptIds.filter(id => !deptOptions.find(d => d.id === id))
        if (invalidDepts.length) rowWarnings.push(`部门ID不存在：${invalidDepts.join('、')}`)

        rows.push(row)
        warnings.push(rowWarnings)
      }
      if (!rows.length) { toast.error('未解析到有效数据，请检查表头'); return }
      setImportRows(rows)
      setImportWarnings(warnings)
    }
    reader.readAsArrayBuffer(file)
  }

  // Build dept path map (id → "祖父/父/子") and flat list with indent level for select
  const buildDeptMeta = (depts: any[], path = '', depth = 0, pathMap: Record<number, string> = [], selectList: { id: number; name: string; depth: number }[] = []) => {
    for (const dept of depts) {
      const fullPath = path ? `${path}/${dept.name}` : dept.name
      pathMap[dept.id] = fullPath
      selectList.push({ id: dept.id, name: dept.name, depth })
      if (dept.children?.length) buildDeptMeta(dept.children, fullPath, depth + 1, pathMap, selectList)
    }
    return { pathMap, selectList }
  }
  const { pathMap: deptPathMap, selectList: deptSelectList } = deptData?.success
    ? buildDeptMeta(deptData.data.departments)
    : { pathMap: {} as Record<number, string>, selectList: [] }
  const deptOptions = deptSelectList

  const employees = data?.success ? data.data.items : []

  const columns: GridColDef[] = [
    { field: 'employee_no', headerName: '工号', width: 100 },
    {
      field: 'name',
      headerName: '姓名',
      flex: 1,
      minWidth: 140,
      renderCell: (params) => {
        const row = params.row as Employee
        return (
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            {row.avatar && <img src={row.avatar} alt="" style={{ width: 24, height: 24, borderRadius: '50%' }} />}
            <span>{row.name}</span>
            {row.english_name && <span style={{ color: '#999' }}>({row.english_name})</span>}
          </Box>
        )
      },
    },
    {
      field: 'gender',
      headerName: '性别',
      width: 70,
      valueGetter: (_, row) => row.gender === 'male' ? '男' : row.gender === 'female' ? '女' : '-',
    },
    {
      field: 'display_title',
      headerName: '岗位等级',
      flex: 1,
      minWidth: 140,
      valueGetter: (_, row) => {
        const levelLabel = BASE_LEVEL_LABELS[row.base_level as BaseLevel] || row.base_level
        const position = row.position || ''
        if (!position) return levelLabel
        // 避免重复（如岗位名已是"高级产品经理")
        if (position.startsWith(levelLabel)) return position
        return `${levelLabel}${position}`
      },
    },
    { field: 'email', headerName: '邮箱', flex: 1.5, minWidth: 160 },
    { field: 'phone', headerName: '手机', width: 130 },
    {
      field: 'departments',
      headerName: '部门',
      flex: 1.5,
      minWidth: 160,
      valueGetter: (_, row) => row.departments?.map((d: any) => deptPathMap[d.department_id] || d.department?.name).join(' | ') || '-',
    },
    {
      field: 'status',
      headerName: '状态',
      width: 100,
      renderCell: (params) => <StatusChip status={params.value} />,
    },
    {
      field: 'wecom_status',
      headerName: 'WeCom',
      width: 100,
      renderCell: (params) => (params.value ? <WeComStatusChip status={params.value} /> : '-'),
    },
    {
      field: 'actions',
      headerName: '操作',
      width: 120,
      sortable: false,
      renderCell: (params) => (
        <Box>
          <IconButton size="small" onClick={() => handleViewDetails(params.row)}>
            <VisibilityIcon fontSize="small" />
          </IconButton>
          <IconButton size="small" onClick={() => handleOpenModal(params.row)}>
            <EditIcon fontSize="small" />
          </IconButton>
          <IconButton size="small" color="error" onClick={() => setDeleteConfirm(params.row)}>
            <DeleteIcon fontSize="small" />
          </IconButton>
        </Box>
      ),
    },
  ]

  usePageActions(
    <>
      <Button variant="outlined" startIcon={<UploadIcon />} onClick={() => { setImportResult(null); setImportRows([]); setImportWarnings([]); setImportFileName(''); setImportDialogOpen(true) }}>
        导入
      </Button>
      <Button variant="contained" startIcon={<AddIcon />} onClick={() => handleOpenModal()}>
        添加员工
      </Button>
    </>
  )

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: 'calc(100vh - 80px)' }}>

      <Card sx={{ flex: 1, display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
        <CardContent sx={{ flexShrink: 0 }}>
          <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 2, alignItems: 'center' }}>
            <TextField
              placeholder="搜索姓名"
              size="small"
              value={search.name}
              onChange={(e) => updateSearch({ name: e.target.value })}
              slotProps={{
                input: {
                  startAdornment: (
                    <InputAdornment position="start">
                      <SearchIcon />
                    </InputAdornment>
                  ),
                },
              }}
            />
            <FormControl size="small" sx={{ minWidth: 120 }}>
              <InputLabel>状态</InputLabel>
              <Select value={search.status} label="状态" onChange={(e) => updateSearch({ status: e.target.value })}>
                <MenuItem value="">全部</MenuItem>
                <MenuItem value="active">在职</MenuItem>
                <MenuItem value="inactive">已停用</MenuItem>
                <MenuItem value="resigned">已离职</MenuItem>
                <MenuItem value="pending">待入职</MenuItem>
              </Select>
            </FormControl>
            <FormControl size="small" sx={{ minWidth: 100 }}>
              <InputLabel>性别</InputLabel>
              <Select value={search.gender} label="性别" onChange={(e) => updateSearch({ gender: e.target.value })}>
                <MenuItem value="">全部</MenuItem>
                <MenuItem value="male">男</MenuItem>
                <MenuItem value="female">女</MenuItem>
              </Select>
            </FormControl>
            <FormControl size="small" sx={{ minWidth: 140 }}>
              <InputLabel>部门</InputLabel>
              <Select value={search.department_id} label="部门" onChange={(e) => updateSearch({ department_id: e.target.value })}>
                <MenuItem value="">全部</MenuItem>
                {deptOptions.map((d) => (
                  <MenuItem key={d.id} value={String(d.id)} sx={{ pl: 2 + d.depth * 2 }}>{d.name}</MenuItem>
                ))}
              </Select>
            </FormControl>
          </Box>
        </CardContent>
        <Box sx={{ flex: 1, px: 2, pb: 2, minHeight: 0 }}>
          <DataGrid
            rows={employees}
            columns={columns}
            rowCount={data?.success ? data.data.total : 0}
            paginationMode="server"
            paginationModel={paginationModel}
            onPaginationModelChange={setPaginationModel}
            pageSizeOptions={[20, 50, 100]}
            disableRowSelectionOnClick
            sx={{ height: '100%', '& .MuiDataGrid-cell': { display: 'flex', alignItems: 'center' } }}
          />
        </Box>
      </Card>

      {/* Add/Edit Dialog */}
      <Dialog open={modalOpen} onClose={() => setModalOpen(false)} maxWidth="md" fullWidth>
        <DialogTitle>{editingEmp ? '编辑员工' : '添加员工'}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1 }}>
            <Grid container spacing={2}>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="姓名"
                  required
                  value={formData.name}
                  onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="英文名"
                  value={formData.english_name}
                  onChange={(e) => setFormData({ ...formData, english_name: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="别名"
                  value={formData.alias}
                  onChange={(e) => setFormData({ ...formData, alias: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="工号"
                  required={!editingEmp}
                  disabled={!!editingEmp}
                  value={formData.employee_no}
                  onChange={(e) => setFormData({ ...formData, employee_no: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="邮箱"
                  value={formData.email}
                  onChange={(e) => setFormData({ ...formData, email: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="手机"
                  value={formData.phone}
                  onChange={(e) => setFormData({ ...formData, phone: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="座机"
                  value={formData.telephone}
                  onChange={(e) => setFormData({ ...formData, telephone: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <Autocomplete
                  options={activePositions}
                  value={formData.position}
                  onChange={(_e, value) => setFormData({ ...formData, position: value || '' })}
                  disableClearable
                  renderInput={(params) => <TextField {...params} label="岗位" required />}
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth>
                  <InputLabel>性别</InputLabel>
                  <Select
                    value={formData.gender}
                    label="性别"
                    onChange={(e) => setFormData({ ...formData, gender: e.target.value })}
                  >
                    <MenuItem value="">无</MenuItem>
                    <MenuItem value="male">男</MenuItem>
                    <MenuItem value="female">女</MenuItem>
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth>
                  <InputLabel>员工等级</InputLabel>
                  <Select
                    value={formData.base_level}
                    label="员工等级"
                    onChange={(e) => setFormData({ ...formData, base_level: e.target.value as BaseLevel })}
                  >
                    {Object.entries(BASE_LEVEL_LABELS).map(([value, label]) => (
                      <MenuItem key={value} value={value}>
                        {label}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="入职日期"
                  type="date"
                  value={formData.hire_date}
                  onChange={(e) => setFormData({ ...formData, hire_date: e.target.value })}
                  fullWidth
                  slotProps={{ inputLabel: { shrink: true } }}
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth>
                  <InputLabel>部门</InputLabel>
                  <Select
                    multiple
                    value={formData.department_ids}
                    label="部门"
                    onChange={(e) => setFormData({ ...formData, department_ids: e.target.value as number[] })}
                  >
                    {deptOptions.map((dept) => (
                      <MenuItem key={dept.id} value={dept.id}>
                        {dept.name}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth>
                  <InputLabel>主部门</InputLabel>
                  <Select
                    value={formData.primary_dept_id}
                    label="主部门"
                    onChange={(e) => setFormData({ ...formData, primary_dept_id: e.target.value })}
                  >
                    <MenuItem value="">无</MenuItem>
                    {deptOptions.map((dept) => (
                      <MenuItem key={dept.id} value={String(dept.id)}>
                        {dept.name}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Grid>
            </Grid>
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setModalOpen(false)}>取消</Button>
          <Button variant="contained" onClick={handleSubmit} disabled={createMutation.isPending || updateMutation.isPending}>
            {editingEmp ? '更新' : '创建'}
          </Button>
        </DialogActions>
      </Dialog>

      {/* Detail Drawer */}
      <Drawer open={drawerOpen} onClose={() => setDrawerOpen(false)} anchor="right">
        <Box sx={{ width: 400, p: 2 }}>
          {selectedEmp && (
            <>
              <Typography variant="h6" sx={{ mb: 2 }}>
                员工详情
              </Typography>
              <Card variant="outlined" sx={{ mb: 2 }}>
                <CardContent>
                  {selectedEmp.avatar && (
                    <Box sx={{ textAlign: 'center', mb: 2 }}>
                      <img src={selectedEmp.avatar} alt="" style={{ width: 80, height: 80, borderRadius: '50%' }} />
                    </Box>
                  )}
                  <Typography><strong>姓名:</strong> {selectedEmp.name}</Typography>
                  {selectedEmp.english_name && <Typography><strong>英文名:</strong> {selectedEmp.english_name}</Typography>}
                  {selectedEmp.alias && <Typography><strong>别名:</strong> {selectedEmp.alias}</Typography>}
                  <Typography><strong>工号:</strong> {selectedEmp.employee_no}</Typography>
                  <Typography><strong>状态:</strong> <StatusChip status={selectedEmp.status} /></Typography>
                  <Typography><strong>岗位等级:</strong> {(() => {
                    const levelLabel = BASE_LEVEL_LABELS[selectedEmp.base_level as BaseLevel] || selectedEmp.base_level
                    const position = selectedEmp.position || ''
                    if (!position) return levelLabel
                    if (position.startsWith(levelLabel)) return position
                    return `${levelLabel}${position}`
                  })()}</Typography>
                  <Typography><strong>邮箱:</strong> {selectedEmp.email || '-'}</Typography>
                  <Typography><strong>手机:</strong> {selectedEmp.phone || '-'}</Typography>
                  {selectedEmp.telephone && <Typography><strong>座机:</strong> {selectedEmp.telephone}</Typography>}
                  <Typography><strong>部门:</strong> {selectedEmp.departments?.map((d) => d.department?.name).join(', ') || '-'}</Typography>
                  {selectedEmp.wecom_userid && <Typography><strong>WeCom ID:</strong> {selectedEmp.wecom_userid}</Typography>}
                  {selectedEmp.wecom_status && (
                    <Typography><strong>WeCom 状态:</strong> <WeComStatusChip status={selectedEmp.wecom_status} /></Typography>
                  )}
                </CardContent>
              </Card>

              {/* 项目等级和认证 */}
              <EmployeeProjectInfo employeeId={selectedEmp.id} employeeName={selectedEmp.name} />

              {/* 审计历史 - 折叠显示 */}
              <Accordion defaultExpanded={false} sx={{ mt: 2 }}>
                <AccordionSummary expandIcon={<ExpandMoreIcon />}>
                  <Typography variant="subtitle1">
                    审计历史 ({auditData?.success ? auditData.data.items.length : 0}条记录)
                  </Typography>
                </AccordionSummary>
                <AccordionDetails>
                  {auditData?.success ? (
                    auditData.data.items.length > 0 ? (
                      auditData.data.items.map((log: AuditLog) => (
                        <Box key={log.id} sx={{ mb: 1, borderBottom: '1px solid #eee', pb: 1 }}>
                          <Typography variant="body2"><strong>{log.action}</strong> - {log.field_name || 'N/A'}</Typography>
                          {log.old_value && <Typography variant="caption" sx={{ display: 'block' }}>旧值: {log.old_value}</Typography>}
                          {log.new_value && <Typography variant="caption" sx={{ display: 'block' }}>新值: {log.new_value}</Typography>}
                          <Typography variant="caption" color="text.secondary">
                            {new Date(log.changed_at).toLocaleString()} by {log.changed_by}
                          </Typography>
                        </Box>
                      ))
                    ) : (
                      <Typography variant="body2" color="text.secondary">无记录</Typography>
                    )
                  ) : (
                    <Typography variant="body2" color="text.secondary">加载中...</Typography>
                  )}
                </AccordionDetails>
              </Accordion>
            </>
          )}
        </Box>
      </Drawer>

      {/* Delete Confirm Dialog */}
      <ConfirmDialog
        open={!!deleteConfirm}
        title="删除员工"
        message={`确定要删除 "${deleteConfirm?.name}" 吗？`}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)}
        confirmColor="error"
        confirmText="删除"
        loading={deleteMutation.isPending}
      />

      {/* Import Dialog */}
      <Dialog open={importDialogOpen} onClose={() => setImportDialogOpen(false)} maxWidth="md" fullWidth>
        <DialogTitle>导入员工</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <Typography variant="body2" color="text.secondary">
              CSV 表头（支持中英文）：name/姓名、employee_no/工号、gender/性别（male/female 或 男/女）、email/邮箱、phone/手机、position/岗位、base_level/等级、hire_date/入职日期、department_ids/部门ID（多个用 | 分隔）
            </Typography>

            {/* File picker */}
            <Box>
              <input
                id="csv-upload"
                type="file"
                accept=".csv"
                style={{ display: 'none' }}
                onChange={(e) => { const f = e.target.files?.[0]; if (f) handleCsvFile(f); e.target.value = '' }}
              />
              <label htmlFor="csv-upload">
                <Button variant="outlined" component="span" startIcon={<UploadIcon />}>
                  选择 CSV 文件
                </Button>
              </label>
              {importFileName && (
                <Typography variant="body2" sx={{ mt: 1 }}>
                  已选择：{importFileName}，解析到 <strong>{importRows.length}</strong> 条记录
                </Typography>
              )}
            </Box>

            {/* Preview table */}
            {importRows.length > 0 && !importResult && (
              <Box>
                {importWarnings.some(w => w.length > 0) && (
                  <Alert severity="warning" sx={{ mb: 1 }}>
                    部分行存在问题，已标注，请确认后再提交
                  </Alert>
                )}
                <Table size="small" sx={{ tableLayout: 'fixed' }}>
                  <TableHead>
                    <TableRow>
                      <TableCell width={40}>#</TableCell>
                      <TableCell>姓名</TableCell>
                      <TableCell>工号</TableCell>
                      <TableCell>性别</TableCell>
                      <TableCell>等级</TableCell>
                      <TableCell>入职日期</TableCell>
                      <TableCell>部门ID</TableCell>
                      <TableCell>问题</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {importRows.map((row, i) => {
                      const warns = importWarnings[i] || []
                      return (
                        <TableRow key={i} sx={warns.length ? { bgcolor: 'warning.50' } : {}}>
                          <TableCell>{i + 1}</TableCell>
                          <TableCell>{row.name}</TableCell>
                          <TableCell>{row.employee_no || <span style={{ color: '#f57c00' }}>缺失</span>}</TableCell>
                          <TableCell>{row.gender === 'male' ? '男' : row.gender === 'female' ? '女' : row.gender || '-'}</TableCell>
                          <TableCell>{row.base_level || '-'}</TableCell>
                          <TableCell>{row.hire_date || '-'}</TableCell>
                          <TableCell>{row.department_ids?.join('、') || '-'}</TableCell>
                          <TableCell sx={{ color: 'warning.main', fontSize: '0.75rem' }}>
                            {warns.join('；') || ''}
                          </TableCell>
                        </TableRow>
                      )
                    })}
                  </TableBody>
                </Table>
              </Box>
            )}

            {/* Duplicate warning */}
            {importResult?.duplicates && importResult.duplicates.length > 0 && (
              <Alert severity="warning">
                以下工号已存在：<strong>{importResult.duplicates.join('、')}</strong>。确认覆盖？
                <Box sx={{ mt: 1, display: 'flex', gap: 1 }}>
                  <Button size="small" variant="contained" color="warning"
                    onClick={() => pendingOverwrite && handleImport(true, pendingOverwrite)}
                    disabled={importLoading}>
                    确认覆盖
                  </Button>
                  <Button size="small" onClick={() => { setImportResult(null); setPendingOverwrite(null) }}>
                    取消
                  </Button>
                </Box>
              </Alert>
            )}

            {/* Result summary */}
            {importResult && !importResult.duplicates?.length && (
              <Alert severity={importResult.errors > 0 ? 'warning' : 'success'}>
                导入完成：新增 {importResult.created}，更新 {importResult.updated}，跳过 {importResult.skipped}，错误 {importResult.errors}
              </Alert>
            )}

            {/* Row results */}
            {importResult?.rows && importResult.rows.length > 0 && !importResult.duplicates?.length && (
              <Table size="small">
                <TableHead>
                  <TableRow>
                    <TableCell>工号</TableCell>
                    <TableCell>姓名</TableCell>
                    <TableCell>结果</TableCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {importResult.rows.map((r, i) => (
                    <TableRow key={i}>
                      <TableCell>{r.employee_no}</TableCell>
                      <TableCell>{r.name}</TableCell>
                      <TableCell>
                        <Chip size="small"
                          label={r.action === 'created' ? '新增' : r.action === 'updated' ? '更新' : r.action === 'skipped' ? '跳过' : r.error || '错误'}
                          color={r.action === 'created' ? 'success' : r.action === 'updated' ? 'info' : r.action === 'error' ? 'error' : 'default'}
                        />
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setImportDialogOpen(false)}>关闭</Button>
          {!importResult?.duplicates?.length && (
            <Button variant="contained"
              onClick={() => handleImport(false)}
              disabled={importLoading || importRows.length === 0}>
              {importLoading ? '导入中...' : `导入 ${importRows.length} 条`}
            </Button>
          )}
        </DialogActions>
      </Dialog>
    </Box>
  )
}
