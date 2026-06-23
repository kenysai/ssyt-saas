# DGT-SaaS 前端开发规范

## UI 组件库

本项目使用 **Material UI (MUI)** 作为 UI 组件库。

### 技术栈

- **UI 框架**: [Material UI v5](https://mui.com/material-ui/getting-started/)
- **图标**: [@mui/icons-material](https://mui.com/material-ui/material-icons/)
- **数据表格**: [@mui/x-data-grid](https://mui.com/x/react-data-grid/)
- **日期选择器**: [@mui/x-date-pickers](https://mui.com/x/react-date-pickers/)
- **树形视图**: [@mui/x-tree-view](https://mui.com/x/react-tree-view/)
- **表单处理**: [react-hook-form](https://react-hook-form.com/) + [zod](https://zod.dev/)
- **状态管理**: [Zustand](https://zustand-demo.pmnd.rs/)
- **数据请求**: [TanStack Query](https://tanstack.com/query/latest)

### 为什么选择 Material UI

1. **Google Material Design**: 遵循 Google 的设计规范，提供一致的用户体验
2. **完整的组件库**: 包含 50+ 预构建组件，覆盖常见业务场景
3. **TypeScript 支持**: 完整的类型定义
4. **主题定制**: 灵活的主题系统，支持深色模式
5. **活跃维护**: 由 MUI Inc. 专业团队维护

## 项目结构

```
frontend/src/
├── app/                    # 应用入口
│   ├── providers.tsx       # 全局 Providers
│   └── router.tsx          # 路由配置
├── components/             # 通用组件
│   ├── AppLayout.tsx       # 主布局
│   ├── ConfirmDialog.tsx   # 确认对话框
│   ├── ToastProvider.tsx   # 消息提示
│   └── StatusChip.tsx      # 状态标签
├── theme/                  # 主题配置
│   ├── theme.ts            # MUI 主题
│   └── palette.ts          # 色彩配置
├── layouts/                # 布局组件
├── pages/                  # 页面组件
├── modules/                # 业务模块
│   ├── organization/
│   ├── employee/
│   ├── project/
│   ├── allocation/
│   └── hr/
├── api/                    # API 客户端
└── store/                  # 状态管理
```

## 组件使用规范

### 1. 导入组件

从 `@mui/material` 导入组件，避免使用默认导入：

```tsx
// ✅ 推荐
import { Button, Card, TextField } from '@mui/material'

// ❌ 避免
import Button from '@mui/material/Button'
```

### 2. 使用 `sx` prop 进行样式定制

MUI 组件支持 `sx` prop，用于快速定制样式：

```tsx
<Box sx={{ 
  display: 'flex', 
  gap: 2, 
  p: 2,
  bgcolor: 'background.paper',
  borderRadius: 1 
}}>
  {/* content */}
</Box>
```

### 3. 使用 Grid 进行布局

使用 MUI 的 Grid 组件替代传统的 Row/Col：

```tsx
<Grid container spacing={2}>
  <Grid size={{ xs: 12, md: 6 }}>
    <TextField fullWidth />
  </Grid>
  <Grid size={{ xs: 12, md: 6 }}>
    <Button fullWidth>Submit</Button>
  </Grid>
</Grid>
```

### 4. 使用 DataGrid 替代 Table

对于数据列表，使用 `DataGrid` 组件：

```tsx
import { DataGrid, GridColDef } from '@mui/x-data-grid'

const columns: GridColDef[] = [
  { field: 'name', headerName: '名称', width: 150 },
  { field: 'status', headerName: '状态', width: 100 },
]

<DataGrid
  rows={data}
  columns={columns}
  initialState={{ pagination: { paginationModel: { pageSize: 20 } } }}
/>
```

### 5. 使用 Dialog 替代 Modal

```tsx
import { Dialog, DialogTitle, DialogContent, DialogActions } from '@mui/material'

<Dialog open={open} onClose={onClose}>
  <DialogTitle>标题</DialogTitle>
  <DialogContent>内容</DialogContent>
  <DialogActions>
    <Button onClick={onClose}>取消</Button>
    <Button variant="contained" onClick={onConfirm}>确定</Button>
  </DialogActions>
</Dialog>
```

### 6. 使用 Snackbar 显示消息

使用项目提供的 `useToast` hook：

```tsx
import { useToast } from '@/components'

const toast = useToast()

toast.success('操作成功')
toast.error('操作失败')
```

## 主题配置

主题文件位于 `src/theme/theme.ts`，当前使用深蓝紫色主题：

```tsx
// 主题色
primary: {
  main: '#7C3AED',  // 深蓝紫色
  light: '#A78BFA',
  dark: '#5B21B6',
}
```

## 表单处理

使用 react-hook-form 处理表单：

```tsx
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'

const schema = z.object({
  name: z.string().min(1, '请输入名称'),
  email: z.string().email('邮箱格式不正确'),
})

const { register, handleSubmit, formState: { errors } } = useForm({
  resolver: zodResolver(schema)
})
```

## 图标使用

从 `@mui/icons-material` 导入图标：

```tsx
import { 
  Add as AddIcon,
  Edit as EditIcon,
  Delete as DeleteIcon,
  Search as SearchIcon,
} from '@mui/icons-material'

<Button startIcon={<AddIcon />}>添加</Button>
```

## 常见组件映射

| Ant Design | Material UI |
|------------|-------------|
| `Table` | `DataGrid` |
| `Card` | `Card` |
| `Button` | `Button` |
| `Form` | `TextField` + `FormControl` |
| `Modal` | `Dialog` |
| `Input` | `TextField` |
| `Select` | `Select` |
| `Space` | `Stack` / `Box` with `gap` |
| `Tag` | `Chip` |
| `message` | `useToast` |
| `Spin` | `CircularProgress` |
| `Row/Col` | `Grid` |
| `Tabs` | `Tabs` |
| `Drawer` | `Drawer` |
| `Switch` | `Switch` |
| `DatePicker` | `DatePicker` (from @mui/x-date-pickers) |

## 参考资料

- [Material UI 官方文档](https://mui.com/material-ui/getting-started/)
- [MUI 组件 API](https://mui.com/material-ui/api/)
- [MUI 主题定制](https://mui.com/material-ui/customization/theming/)
- [MUI Grid 系统](https://mui.com/system/grid/)
- [DataGrid 文档](https://mui.com/x/react-data-grid/)
- [react-hook-form 文档](https://react-hook-form.com/)
