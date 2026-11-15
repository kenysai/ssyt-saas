import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18n from 'i18next'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { auditApi } from '@/modules/audit/api'
import { assetApi } from '@/modules/asset/api'
import { positionConfigApi } from '@/modules/position_config/api'
import { passkeyApi } from '@/modules/user/api'
import { techStackConfigApi } from '@/modules/tech_stack_config/api'
import { apiClient } from '@/api/client'
import { PersonalSettingsPage, SystemSettingsPage } from './SettingsPage'

// The pages behind the other entries are not what is tested here.
vi.mock('@/modules/user/pages/UserListPage', () => ({ UserListPage: () => <div>user list page</div> }))
vi.mock('@/modules/user/components/RoleManagement', () => ({ RoleManagement: () => <div>role page</div> }))

beforeEach(() => {
  vi.spyOn(auditApi, 'list').mockResolvedValue({ success: true, data: { items: [], has_more: false } })
  vi.spyOn(auditApi, 'status').mockResolvedValue({ success: false, data: null as never })
})
afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

describe('system settings: the audit log entry', () => {
  it('is not offered to someone without audit:view', () => {
    useAuthStore.setState({ permissions: ['config:edit'], user: { user_id: 'u', name: 'U', roles: ['hr'] } })
    renderWithProviders(<SystemSettingsPage />)
    expect(screen.getByRole('button', { name: '公司' })).toBeInTheDocument() // the page itself is there
    expect(screen.queryByRole('button', { name: '审计日志' })).not.toBeInTheDocument()
  })

  // Users and roles are the administrator's: the finance role opens this page for the level rates alone.
  it('keeps the users and the roles to the administrator, and offers finance the rate cards', () => {
    useAuthStore.setState({ permissions: ['settlement:manage'], user: { user_id: 'u-fin', name: 'Fin', roles: ['finance'] } })
    renderWithProviders(<SystemSettingsPage />)
    expect(screen.getByRole('button', { name: '职级单价' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '用户列表' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '角色管理' })).not.toBeInTheDocument()
  })

  it('opens the audit log for someone with audit:view', async () => {
    useAuthStore.setState({ permissions: ['audit:view'], user: { user_id: 'u', name: 'U', roles: ['auditor'] } })
    renderWithProviders(<SystemSettingsPage />)
    await userEvent.click(screen.getByRole('button', { name: '审计日志' }))
    expect(await screen.findByRole('heading', { name: '审计日志' })).toBeInTheDocument()
    expect(await screen.findByText('这个范围内没有符合条件的记录')).toBeInTheDocument()
  })

  it('is offered to an administrator, who holds every permission', () => {
    useAuthStore.setState({ permissions: [], user: { user_id: 'dev', name: 'Dev', roles: ['admin'] } })
    renderWithProviders(<SystemSettingsPage />)
    expect(screen.getByRole('button', { name: '审计日志' })).toBeInTheDocument()
  })
})

// What axios rejects with for a non-2xx answer: its own English text, and the server's envelope in response.data.
const httpError = (status: number, error: object) =>
  Object.assign(new Error(`Request failed with status code ${status}`), { response: { status, data: { success: false, error } } })

describe('personal settings: error messages', () => {
  afterEach(async () => {
    vi.unstubAllGlobals()
    await i18n.changeLanguage('zh')
  })

  it('has no password to change: the account is secured by Passkeys and the WeCom binding', () => {
    renderWithProviders(<PersonalSettingsPage />)
    expect(screen.queryByRole('button', { name: '修改密码' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Passkey' })).toBeInTheDocument()
  })

  it("does not show axios' own text when a passkey cannot be added", async () => {
    vi.stubGlobal('PublicKeyCredential', function PublicKeyCredential() {})
    vi.spyOn(passkeyApi, 'list').mockResolvedValue({ success: true, data: [] })
    vi.spyOn(passkeyApi, 'registerBegin').mockRejectedValue(httpError(400, { code: 'AUTH_PASSKEY_BEGIN_FAILED', message: 'webauthn: bad config' }))
    renderWithProviders(<PersonalSettingsPage />)
    await userEvent.click(screen.getByRole('button', { name: 'Passkey' }))
    await userEvent.click(await screen.findByRole('button', { name: '添加 Passkey' }))
    await userEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: '注册' }))
    expect(await screen.findByText('无法开始通行密钥注册')).toBeInTheDocument()
    expect(screen.queryByText(/Request failed/)).not.toBeInTheDocument()
  })
})

describe('system settings: a panel whose dialog keeps its own values', () => {
  beforeEach(() => {
    useAuthStore.setState({ permissions: ['config:edit', 'asset:edit'], user: { user_id: 'dev', name: 'Dev', roles: ['admin'] } })
    vi.spyOn(positionConfigApi, 'list').mockResolvedValue({ success: true, data: { items: [], total: 0 } })
    vi.spyOn(techStackConfigApi, 'list').mockResolvedValue({ success: true, data: { items: [], total: 0 } })
    vi.spyOn(assetApi, 'listCategories').mockResolvedValue({ success: true, data: [] })
  })

  const openDialog = async (entry: string, add: string) => {
    renderWithProviders(<SystemSettingsPage />)
    await userEvent.click(screen.getByRole('button', { name: entry }))
    await userEvent.click(await screen.findByRole('button', { name: add }))
    return screen.findByRole('dialog')
  }

  // The name is the field's own business now: it refuses an empty one under the box, and the server is not asked.
  it('says what a position needs under the field, and sends nothing', async () => {
    const create = vi.spyOn(positionConfigApi, 'create')
    const dialog = await openDialog('岗位配置', '添加岗位')
    await userEvent.click(within(dialog).getByRole('button', { name: '创建' }))
    expect(await screen.findByText('请填写岗位名称')).toBeInTheDocument()
    expect(create).not.toHaveBeenCalled()
  })

  it('creates the position once a name is given, in the order it stands in', async () => {
    const create = vi.spyOn(positionConfigApi, 'create').mockResolvedValue({ success: true, data: { id: 1 } } as never)
    const dialog = await openDialog('岗位配置', '添加岗位')
    await userEvent.type(within(dialog).getByLabelText('岗位名称'), '前端工程师')
    await userEvent.click(within(dialog).getByRole('button', { name: '创建' }))
    await vi.waitFor(() => expect(create).toHaveBeenCalledWith({ name: '前端工程师', category: 'general', sort_order: 0 }))
  })

  it('says what an asset category needs under the field, and sends nothing', async () => {
    const create = vi.spyOn(assetApi, 'createCategory')
    const dialog = await openDialog('资产分类', '新增分类')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    expect(await screen.findByText('请填写分类名称')).toBeInTheDocument()
    expect(create).not.toHaveBeenCalled()
  })

  it('says what a tech stack needs under the field, and sends nothing', async () => {
    const create = vi.spyOn(techStackConfigApi, 'create')
    const dialog = await openDialog('技术栈配置', '新增')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    expect(await screen.findByText('请填写技术栈名称')).toBeInTheDocument()
    expect(create).not.toHaveBeenCalled()
  })
})

describe('system settings: modular data management', () => {
  it('separates system configuration data and application business data, and supports selective export and 3-mode import', async () => {
    useAuthStore.setState({ permissions: ['config:edit'], user: { user_id: 'dev', name: 'Dev', roles: ['admin'] } })
    const getSpy = vi.spyOn(apiClient, 'get').mockImplementation((async (url: string) => {
      if (url === '/api/admin/overview') {
        return {
          success: true,
          data: {
            domains: [
              {
                code: 'org_dict',
                category: 'system_config',
                tables: ['companies', 'workplaces'],
                depends_on: [],
                table_rows: { companies: 3, workplaces: 10 },
                total_rows: 13,
              },
              {
                code: 'rbac_config',
                category: 'system_config',
                tables: ['permissions', 'roles', 'role_permissions'],
                depends_on: [],
                table_rows: { permissions: 42, roles: 8, role_permissions: 120 },
                total_rows: 170,
              },
              {
                code: 'org_hr',
                category: 'app_data',
                tables: ['departments', 'employees'],
                depends_on: ['org_dict'],
                table_rows: { departments: 12, employees: 85 },
                total_rows: 97,
              },
            ],
          },
        }
      }
      return { success: true, data: {} }
    }) as never)

    renderWithProviders(<SystemSettingsPage />)
    await userEvent.click(screen.getByRole('button', { name: '数据管理' }))

    // Default tab shows System Configuration domains
    expect(await screen.findByText('组织与业务基础字典')).toBeInTheDocument()
    expect(screen.getByText('角色与权限矩阵配置')).toBeInTheDocument()
    expect(screen.getByText('13 条记录')).toBeInTheDocument()
    expect(screen.getByText('170 条记录')).toBeInTheDocument()

    // Switch to Application Business Data tab
    await userEvent.click(screen.getByRole('tab', { name: /应用业务数据/ }))
    expect(await screen.findByText('组织架构与员工人事')).toBeInTheDocument()
    expect(screen.getByText('97 条记录')).toBeInTheDocument()
    expect(screen.getByText('上游依赖：')).toBeInTheDocument()

    // Verify 3 import conflict modes are rendered
    expect(screen.getByText('增量跳过（安全默认）')).toBeInTheDocument()
    expect(screen.getByText('主键覆盖更新（推荐同步）')).toBeInTheDocument()
    expect(screen.getByText('清空表后重建（高危）')).toBeInTheDocument()

    expect(getSpy).toHaveBeenCalledWith('/api/admin/overview')
  })
})
