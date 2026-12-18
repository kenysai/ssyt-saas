import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Route, Routes } from 'react-router-dom'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { AppLayout } from './AppLayout'

function BrokenPage(): never {
  throw new TypeError('object is not iterable')
}

beforeEach(() => {
  vi.spyOn(console, 'error').mockImplementation(() => {})
  useAuthStore.setState({ isAuthenticated: true, user: { user_id: 'u', name: 'Tester', roles: ['admin'] }, menus: [], permissions: [] })
})
afterEach(() => vi.restoreAllMocks())

describe('AppLayout', () => {
  it('keeps the layout and tells the user when the routed page throws, instead of a white screen', () => {
    renderWithProviders(
      <Routes>
        <Route element={<AppLayout />}>
          <Route path="*" element={<BrokenPage />} />
        </Route>
      </Routes>,
      { route: '/anything' },
    )
    expect(screen.getByText('页面出错了')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '重新加载' })).toBeInTheDocument()
    expect(screen.getAllByRole('navigation').length).toBeGreaterThanOrEqual(2) // the breadcrumb and the side menu are still there
  })

  describe('the collapsed (icon rail) sidebar', () => {
    // jsdom has no Element.animate, which the collapse slide uses.
    beforeEach(() => { HTMLElement.prototype.animate = vi.fn() as never })
    afterEach(() => { delete (HTMLElement.prototype as { animate?: unknown }).animate })

    const collapsedAt = async (route: string) => {
      renderWithProviders(
        <Routes>
          <Route element={<AppLayout />}>
            <Route path="*" element={<div>page</div>} />
          </Route>
        </Routes>,
        { route },
      )
      await userEvent.click(screen.getByRole('button', { name: '收起侧边栏' }))
    }

    // Projects and the people on them are siblings now, so an entry with a sub-menu is the recruitment one.
    it('shows the sub-menu of an entry beside it when the pointer is on the entry', async () => {
      await collapsedAt('/')
      expect(screen.queryByRole('button', { name: '候选人管理' })).not.toBeInTheDocument()
      await userEvent.hover(screen.getByRole('button', { name: '招聘管理' }))
      expect(await screen.findByRole('button', { name: '候选人管理' })).toBeInTheDocument()
      expect(screen.getByRole('button', { name: '面试日历' })).toBeInTheDocument()
    })

    it('goes to the chosen page and closes the panel', async () => {
      await collapsedAt('/')
      await userEvent.hover(screen.getByRole('button', { name: '招聘管理' }))
      await userEvent.click(await screen.findByRole('button', { name: '候选人管理' }))
      expect(within(screen.getAllByRole('navigation')[0]).getByText('候选人管理')).toBeInTheDocument()
      await waitFor(() => expect(screen.queryByRole('button', { name: '候选人管理' })).not.toBeInTheDocument())
    })

    it('closes the panel on Escape', async () => {
      await collapsedAt('/')
      await userEvent.hover(screen.getByRole('button', { name: '招聘管理' }))
      await screen.findByRole('button', { name: '候选人管理' })
      await userEvent.keyboard('{Escape}')
      await waitFor(() => expect(screen.queryByRole('button', { name: '候选人管理' })).not.toBeInTheDocument())
    })

    it('marks the page the user is on inside the panel', async () => {
      await collapsedAt('/hr/candidates')
      await userEvent.hover(screen.getByRole('button', { name: '招聘管理' }))
      expect(await screen.findByRole('button', { name: '候选人管理' })).toHaveAttribute('aria-current', 'page')
      expect(screen.getByRole('button', { name: '面试日历' })).not.toHaveAttribute('aria-current')
    })
  })

  describe('the order of the menu groups', () => {
    it('puts the human resources group after projects and resources', () => {
      renderWithProviders(
        <Routes>
          <Route element={<AppLayout />}>
            <Route path="*" element={<div>page</div>} />
          </Route>
        </Routes>,
        { route: '/' },
      )
      const sideNav = screen.getAllByRole('navigation')[1]
      const headings = within(sideNav)
        .getAllByText(/^(组织与人员|项目与资源|人力资源)$/)
        .map((el) => el.textContent)
      expect(headings).toEqual(['组织与人员', '项目与资源', '人力资源'])
      expect(within(sideNav).getByRole('button', { name: '招聘管理' })).toBeInTheDocument()
      // a project and its staffing sit side by side in that group
      expect(within(sideNav).getByRole('button', { name: '项目管理' })).toBeInTheDocument()
      expect(within(sideNav).getByRole('button', { name: '资源调度' })).toBeInTheDocument()
    })
  })

  describe('the merged project and resource group', () => {
    const at = (route: string) =>
      renderWithProviders(
        <Routes>
          <Route element={<AppLayout />}>
            <Route path="*" element={<div>page</div>} />
          </Route>
        </Routes>,
        { route },
      )

    it('lists projects and resource scheduling as siblings, and selects only the page you are on', () => {
      at('/allocation/changes')
      expect(screen.getByRole('button', { name: '项目管理' })).not.toHaveAttribute('aria-current')
      expect(screen.getByRole('button', { name: '资源调度' })).not.toHaveAttribute('aria-current')
      expect(screen.getByRole('button', { name: '变更记录' })).toHaveAttribute('aria-current', 'page')
      expect(screen.getByRole('button', { name: '客户' })).toBeInTheDocument()
      const crumbs = screen.getAllByRole('navigation')[0]
      expect(crumbs).toHaveTextContent('变更记录')
    })

    it('selects only the scheduling entry on /allocation itself', () => {
      at('/allocation')
      expect(screen.getByRole('button', { name: '资源调度' })).toHaveAttribute('aria-current', 'page')
      expect(screen.getByRole('button', { name: '变更记录' })).not.toHaveAttribute('aria-current')
      expect(screen.getByRole('button', { name: '项目管理' })).not.toHaveAttribute('aria-current')
    })
  })

  describe('the recruitment AI settings entry', () => {
    const at = (permissions: string[], roles: string[] = ['hr']) => {
      useAuthStore.setState({ isAuthenticated: true, user: { user_id: 'u', name: 'T', roles }, menus: ['menu:hr'], permissions })
      return renderWithProviders(
        <Routes>
          <Route element={<AppLayout />}>
            <Route path="*" element={<div>page</div>} />
          </Route>
        </Routes>,
        { route: '/hr/jobs' },
      )
    }

    it('is listed for who holds recruit:settings, and for an administrator', () => {
      at(['recruit:view', 'recruit:settings'])
      expect(screen.getByRole('button', { name: '招聘 AI 设置' })).toBeInTheDocument()
    })

    it('is not listed without the permission', () => {
      at(['recruit:view'])
      expect(screen.getByRole('button', { name: '职位管理' })).toBeInTheDocument()
      expect(screen.queryByRole('button', { name: '招聘 AI 设置' })).not.toBeInTheDocument()
    })

    it('is listed for an administrator whose permission list is empty', () => {
      at([], ['admin'])
      expect(screen.getByRole('button', { name: '招聘 AI 设置' })).toBeInTheDocument()
    })
  })

  describe('the talent pool and the historical resume library entries (M5)', () => {
    const at = (permissions: string[], roles: string[] = ['hr']) => {
      useAuthStore.setState({ isAuthenticated: true, user: { user_id: 'u', name: 'T', roles }, menus: ['menu:hr'], permissions })
      return renderWithProviders(
        <Routes>
          <Route element={<AppLayout />}>
            <Route path="*" element={<div>page</div>} />
          </Route>
        </Routes>,
        { route: '/hr/pool' },
      )
    }

    it('lists the talent pool for everybody who has the HR menu, and the library only with recruit:archive-view', () => {
      at(['recruit:view'])
      expect(screen.getByRole('button', { name: '储备人才库' })).toBeInTheDocument()
      expect(screen.queryByRole('button', { name: '历史简历库' })).not.toBeInTheDocument()
    })

    it('lists the library for who holds recruit:archive-view, and for an administrator', () => {
      const { unmount } = at(['recruit:view', 'recruit:archive-view'])
      expect(screen.getByRole('button', { name: '历史简历库' })).toBeInTheDocument()
      unmount()
      at([], ['admin'])
      expect(screen.getByRole('button', { name: '历史简历库' })).toBeInTheDocument()
    })

    it('does not list the library for who can manage it but not read it (the two are separate permissions)', () => {
      at(['recruit:view', 'recruit:archive'])
      expect(screen.queryByRole('button', { name: '历史简历库' })).not.toBeInTheDocument()
    })
  })
  describe('the recruitment entries are grouped as flow, talent and setup, in that order', () => {
    const at = (route: string, roles: string[] = ['admin']) => {
      useAuthStore.setState({ isAuthenticated: true, user: { user_id: 'u', name: 'T', roles }, menus: ['menu:hr'], permissions: [] })
      return renderWithProviders(
        <Routes>
          <Route element={<AppLayout />}>
            <Route path="*" element={<div>page</div>} />
          </Route>
        </Routes>,
        { route },
      )
    }
    const names = () => screen.getAllByRole('button').map((b) => b.textContent)

    it('lists the three groups under the human resources heading, and opens the one the page belongs to', () => {
      at('/hr/candidates')
      expect(names().filter((n) => ['招聘管理', '人才库', '招聘设置'].includes(n ?? ''))).toEqual(['招聘管理', '人才库', '招聘设置'])
      expect(names().filter((n) => ['数据大屏', '候选人管理', '招聘看板', '面试日历', '待入职'].includes(n ?? ''))).toEqual([
        '数据大屏', '候选人管理', '招聘看板', '面试日历', '待入职',
      ])
      expect(screen.queryByRole('button', { name: '储备人才库' })).not.toBeInTheDocument()
    })

    it('puts the talent pool before the library, and the job list, the teams, the recycle bin and the AI settings in that order', () => {
      const { unmount } = at('/hr/pool')
      expect(names().filter((n) => ['储备人才库', '历史简历库'].includes(n ?? ''))).toEqual(['储备人才库', '历史简历库'])
      unmount()
      at('/hr/trash')
      expect(names().filter((n) => ['职位管理', '项目组', '回收站', '招聘 AI 设置'].includes(n ?? ''))).toEqual([
        '职位管理', '项目组', '回收站', '招聘 AI 设置',
      ])
    })

    it('names the group in the breadcrumb of a page', () => {
      at('/hr/archive')
      const crumbs = screen.getAllByRole('navigation')[0]
      expect(crumbs).toHaveTextContent('人才库')
      expect(crumbs).toHaveTextContent('历史简历库')
    })
  })

  describe('the toolbox group', () => {
    it('renders the toolbox under its own "工具" group heading instead of hanging under "分析"', () => {
      useAuthStore.setState({
        isAuthenticated: true,
        user: { user_id: 'u', name: 'T', roles: ['admin'] },
        menus: ['menu:reports', 'menu:tools'],
        permissions: [],
      })
      renderWithProviders(
        <Routes>
          <Route element={<AppLayout />}>
            <Route path="*" element={<div>page</div>} />
          </Route>
        </Routes>,
        { route: '/' },
      )
      const sideNav = screen.getAllByRole('navigation')[1]
      expect(within(sideNav).getByText('分析')).toBeInTheDocument()
      expect(within(sideNav).getByText('工具')).toBeInTheDocument()
      expect(within(sideNav).getByRole('button', { name: '工具箱' })).toBeInTheDocument()
    })
  })
})
