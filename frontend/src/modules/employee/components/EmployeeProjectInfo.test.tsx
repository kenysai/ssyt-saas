import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { projectApi } from '@/modules/project/api'
import { certificationApi, clientCertificationApi, type EmployeeAllCertifications } from '../api'
import { EmployeeProjectInfo } from './EmployeeProjectInfo'

const ok = <T,>(data: T) => ({ success: true as const, data })

const clientCert = {
  id: 1, employee_id: 7, client_id: 5, level: 'L2', certified_at: '2026-03-01T00:00:00Z', notes: '通过面谈',
  // The legal name is what the API carries; the short name is what every screen shows.
  client: { id: 5, name: '甲客户科技有限公司', short_name: '甲客户' },
}
const projectCert = { id: 2, employee_id: 7, project_id: 9, level: 'L3', certified_at: '2026-04-02T00:00:00Z', project: { id: 9, name: '乙项目' } }

function mockCerts(data: Partial<EmployeeAllCertifications>) {
  vi.spyOn(certificationApi, 'getAllByEmployee').mockResolvedValue(ok({
    client_certifications: [], project_certifications: [], client_certifications_by_client: {}, project_certifications_by_project: {}, ...data,
  }) as never)
  vi.spyOn(projectApi, 'options').mockResolvedValue(ok([]) as never)
}

afterEach(() => vi.restoreAllMocks())

describe('EmployeeProjectInfo', () => {
  it('lists the client certifications grouped by client, with level, date and notes', async () => {
    mockCerts({ client_certifications: [clientCert], client_certifications_by_client: { 5: [clientCert] } } as never)
    renderWithProviders(<EmployeeProjectInfo employeeId={7} employeeName="张三" />)
    // the group title is the client's short name, not its legal one
    expect(await screen.findByText('甲客户')).toBeInTheDocument()
    expect(screen.queryByText('甲客户科技有限公司')).not.toBeInTheDocument()
    expect(screen.getByText('L2')).toBeInTheDocument()
    expect(screen.getByText('2026-03-01')).toBeInTheDocument()
    expect(screen.getByText('通过面谈')).toBeInTheDocument()
  })

  it('shows the empty state when there are no certifications', async () => {
    mockCerts({})
    renderWithProviders(<EmployeeProjectInfo employeeId={7} employeeName="张三" />)
    expect(await screen.findByText('暂无客户认证')).toBeInTheDocument()
  })

  it('lists the project certifications on the project tab', async () => {
    mockCerts({ project_certifications: [projectCert], project_certifications_by_project: { 9: [projectCert] } } as never)
    renderWithProviders(<EmployeeProjectInfo employeeId={7} employeeName="张三" />)
    await userEvent.click(await screen.findByRole('tab', { name: /项目/ }))
    expect(await screen.findByText('乙项目')).toBeInTheDocument()
    expect(screen.getByText('L3')).toBeInTheDocument()
  })

  it('names a client by its short name in the picker, the way the lists do', async () => {
    mockCerts({})
    vi.spyOn(projectApi, 'options').mockResolvedValue(ok([
      { id: 9, name: '乙项目', status: 'active', client_id: 5, client_name: '滴滴出行科技有限公司', client_short_name: '滴滴' },
      { id: 10, name: '丙项目', status: 'active', client_id: 6, client_name: '无名客户' },
    ]) as never)
    renderWithProviders(<EmployeeProjectInfo employeeId={7} employeeName="张三" />)
    await userEvent.click(await screen.findByRole('button', { name: "添加客户认证" }))
    const dialog = await screen.findByRole('dialog')
    await userEvent.click(within(dialog).getByRole('combobox', { name: '客户' }))
    expect(await screen.findByTitle('滴滴')).toBeInTheDocument()
    // a client without one keeps its full name
    expect(screen.getByTitle('无名客户')).toBeInTheDocument()
  })

  it('deletes a client certification with the delete button of its row', async () => {
    mockCerts({ client_certifications: [clientCert], client_certifications_by_client: { 5: [clientCert] } } as never)
    const del = vi.spyOn(clientCertificationApi, 'delete').mockResolvedValue(ok(null) as never)
    renderWithProviders(<EmployeeProjectInfo employeeId={7} employeeName="张三" />)
    const row = (await screen.findByText('L2')).closest('div')!.parentElement!
    await userEvent.click(within(row).getByRole('button', { name: '删除' }))
    await waitFor(() => expect(del).toHaveBeenCalledWith(1))
  })

  it('says under the level and the date what a project certification is missing, and sends nothing', async () => {
    mockCerts({ project_certifications: [projectCert], project_certifications_by_project: { 9: [projectCert] } } as never)
    const create = vi.spyOn(certificationApi, 'create')
    renderWithProviders(<EmployeeProjectInfo employeeId={7} employeeName="张三" />)
    await userEvent.click(await screen.findByRole('tab', { name: /项目/ }))
    await userEvent.click(await screen.findByRole('button', { name: '添加认证' }))
    const dialog = await screen.findByRole('dialog')
    await userEvent.click(within(dialog).getByRole('button', { name: '创建' }))
    expect((await within(dialog).findAllByText('请填写认证等级和日期')).length).toBeGreaterThan(0)
    expect(create).not.toHaveBeenCalled()
  })

  it('says under the client, the level and the date what a client certification is missing, and sends nothing', async () => {
    mockCerts({})
    const create = vi.spyOn(clientCertificationApi, 'create')
    renderWithProviders(<EmployeeProjectInfo employeeId={7} employeeName="张三" />)
    await userEvent.click(await screen.findByRole('button', { name: '添加客户认证' }))
    const dialog = await screen.findByRole('dialog')
    await userEvent.click(within(dialog).getByRole('button', { name: '创建' }))
    expect((await within(dialog).findAllByText('请选择客户并填写认证等级和日期')).length).toBeGreaterThan(0)
    expect(create).not.toHaveBeenCalled()
  })
})
