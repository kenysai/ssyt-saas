import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { employeeApi } from '@/modules/employee/api'
import { projectApi } from '@/modules/project/api'
import { allocationApi, type AssignmentChangeLog } from '../api'
import { ChangeRemarkDialog, type RemarkPreset } from './ChangeRemarkDialog'

afterEach(() => vi.restoreAllMocks())

const preset: RemarkPreset = { employee: { id: 1, name: '张三', employee_no: 'E001' }, project: { id: 5, name: '滴滴' }, assignmentId: 9 }
const created = {} as AssignmentChangeLog
const text = () => screen.getByLabelText('备注', { exact: false, selector: 'textarea' })

function show(p?: RemarkPreset, onClose = () => {}) {
  vi.spyOn(employeeApi, 'options').mockResolvedValue({ success: true, data: [] })
  vi.spyOn(projectApi, 'options').mockResolvedValue({ success: true, data: [] })
  return renderWithProviders(<ChangeRemarkDialog open preset={p} onClose={onClose} />)
}

describe('ChangeRemarkDialog', () => {
  it('renders nothing while closed', () => {
    const { container } = renderWithProviders(<ChangeRemarkDialog open={false} onClose={() => {}} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('warns that a remark cannot be changed afterwards', async () => {
    show(preset)
    await userEvent.hover(screen.getByTestId('info-hint'))
    expect(await screen.findByText(/不能修改或删除/)).toBeInTheDocument()
  })

  it('cannot save without an employee, without text, or with text of blanks only', async () => {
    show()
    const save = screen.getByRole('button', { name: '保存' })
    expect(save).toBeDisabled()
    await userEvent.type(text(), 'hello') // still no employee
    expect(save).toBeDisabled()
  })

  it('with the employee fixed by the row, blanks only is still not a remark', async () => {
    show(preset)
    const save = screen.getByRole('button', { name: '保存' })
    expect(save).toBeDisabled()
    await userEvent.type(text(), '   ')
    expect(save).toBeDisabled()
    await userEvent.type(text(), '客户要求延期')
    expect(save).toBeEnabled()
  })

  it('shows what the row already says as fixed fields', () => {
    show(preset)
    expect(screen.getByLabelText('员工')).toBeDisabled()
    expect(screen.getByLabelText('员工')).toHaveValue('张三 (E001)')
    expect(screen.getByLabelText('项目（选填）')).toBeDisabled()
    expect(screen.getByLabelText('项目（选填）')).toHaveValue('滴滴')
  })

  it('counts characters, and refuses more than 500 of them', async () => {
    show(preset)
    const save = screen.getByRole('button', { name: '保存' })
    await userEvent.click(text())
    await userEvent.paste('字'.repeat(500))
    expect(screen.getByText('500 / 500')).toBeInTheDocument()
    expect(save).toBeEnabled()
    await userEvent.paste('字')
    expect(screen.getByText('501 / 500')).toBeInTheDocument()
    expect(save).toBeDisabled()
  })

  it('counts an emoji as one character, as the server does', async () => {
    show(preset)
    await userEvent.click(text())
    await userEvent.paste('😀'.repeat(500))
    expect(screen.getByText('500 / 500')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '保存' })).toBeEnabled()
  })

  it('sends the trimmed remark with the row\'s employee, project and assignment, then closes', async () => {
    const spy = vi.spyOn(allocationApi, 'addChangeRemark').mockResolvedValue({ success: true, data: created })
    const onClose = vi.fn()
    show(preset, onClose)
    await userEvent.type(text(), '  客户要求延期  ')
    await userEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(spy).toHaveBeenCalledWith({ employee_id: 1, project_id: 5, assignment_id: 9, remark: '客户要求延期' }))
    await waitFor(() => expect(onClose).toHaveBeenCalled())
    expect(await screen.findByText('备注已添加')).toBeInTheDocument()
  })

  it('lets the user pick the employee and the project when nothing is preset', async () => {
    vi.spyOn(employeeApi, 'options').mockResolvedValue({
      success: true,
      data: [{ id: 7, name: '李四', employee_no: 'E007', status: 'active', position: '', department_ids: [], department_name: '' }],
    })
    vi.spyOn(projectApi, 'options').mockResolvedValue({ success: true, data: [{ id: 3, name: '美团', status: 'active', client_id: 1, client_name: 'C' }] })
    const spy = vi.spyOn(allocationApi, 'addChangeRemark').mockResolvedValue({ success: true, data: created })
    renderWithProviders(<ChangeRemarkDialog open onClose={() => {}} />)
    await userEvent.click(screen.getByRole('combobox', { name: /员工/ }))
    // antd's auto-complete: the item that takes the click carries its text; the role="option" copies do not
    await userEvent.click(await screen.findByText('李四 (E007)', { selector: '.ant-select-item-option-content' }))
    await userEvent.click(screen.getByRole('combobox', { name: /项目/ }))
    await userEvent.click(await screen.findByText('美团', { selector: '.ant-select-item-option-content' }))
    await userEvent.type(text(), '谈过话')
    await userEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(spy).toHaveBeenCalledWith({ employee_id: 7, project_id: 3, assignment_id: undefined, remark: '谈过话' }))
  })

  const notFound = (code: string, message: string) => ({ response: { status: 404, data: { error: { code, message } } } })

  it.each([
    ['ALLOCATION_CHANGE_EMPLOYEE_NOT_FOUND', 'employee not found', '员工不存在、已删除或不在你的权限范围内'],
    ['ALLOCATION_CHANGE_PROJECT_NOT_FOUND', 'project not found', '项目不存在'],
    ['ALLOCATION_CHANGE_ASSIGNMENT_NOT_FOUND', 'assignment not found', '这条分配记录不存在'],
  ])('on a 404 %s says what was not found, and stays open', async (code, message, shown) => {
    vi.spyOn(allocationApi, 'addChangeRemark').mockRejectedValue(notFound(code, message))
    const onClose = vi.fn()
    show(preset, onClose)
    await userEvent.type(text(), 'x')
    await userEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText(shown)).toBeInTheDocument()
    expect(onClose).not.toHaveBeenCalled()
    expect(screen.getByRole('button', { name: '保存' })).toBeEnabled()
  })

  it('does not blame the employee for a 404 without a known code', async () => {
    vi.spyOn(allocationApi, 'addChangeRemark').mockRejectedValue({ response: { status: 404, data: {} } })
    show(preset)
    await userEvent.type(text(), 'x')
    await userEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText('添加备注失败')).toBeInTheDocument()
    expect(screen.queryByText(/员工不存在/)).not.toBeInTheDocument()
  })

  it('shows the server\'s message for another failure, and keeps the text', async () => {
    vi.spyOn(allocationApi, 'addChangeRemark').mockRejectedValue({ response: { status: 400, data: { error: { message: 'assignment does not belong to the employee' } } } })
    show(preset)
    await userEvent.type(text(), '保留我')
    await userEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText('assignment does not belong to the employee')).toBeInTheDocument()
    expect(text()).toHaveValue('保留我')
  })
})
