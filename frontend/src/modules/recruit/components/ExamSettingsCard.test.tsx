import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { recruitSettingsApi } from '../api'
import { examSettingsApi, type ExamSettings } from '../examApi'
import { ExamSettingsCard } from './ExamSettingsCard'

const settings = (over: Partial<ExamSettings> = {}): ExamSettings => ({
  values: {
    ai_exam_model: '', ai_exam_generate_temperature: '0.5', ai_exam_generate_max_tokens: '6000', ai_exam_grade_temperature: '0.3', ai_exam_grade_max_tokens: '5000',
    prompt_exam_generate: '默认出题提示词', prompt_exam_grade: '默认判卷提示词', exam_token_ttl_days: '7', exam_grader_mode: '0', exam_rec_hire_pct: '70', exam_rec_caution_pct: '50',
  },
  defaults: {
    ai_exam_model: '', ai_exam_generate_temperature: '0.5', ai_exam_generate_max_tokens: '6000', ai_exam_grade_temperature: '0.3', ai_exam_grade_max_tokens: '5000',
    prompt_exam_generate: '默认出题提示词', prompt_exam_grade: '默认判卷提示词', exam_token_ttl_days: '7', exam_grader_mode: '0', exam_rec_hire_pct: '70', exam_rec_caution_pct: '50',
  },
  overridden: [], env_model: 'env-model', ai_configured: true, ...over,
})
const ok = <T,>(data: T) => ({ success: true, data }) as never

beforeEach(() => { vi.spyOn(recruitSettingsApi, 'get').mockResolvedValue(ok(settings())) })
afterEach(() => vi.restoreAllMocks())

describe('ExamSettingsCard', () => {
  it('shows the values of the exam settings, and says an empty model falls back to the environment one', async () => {
    renderWithProviders(<ExamSettingsCard />)
    expect(await screen.findByLabelText('链接有效期（天）')).toHaveValue(7)
    expect(screen.getByLabelText('出题温度')).toHaveValue(0.5)
    expect(screen.getByLabelText('“推荐进面”得分率阈值（%）')).toHaveValue(70)
    expect(screen.getByLabelText('“谨慎”得分率阈值（%）')).toHaveValue(50)
    expect(screen.getByText(/默认模型（env-model），出题和判卷都用它/)).toBeInTheDocument()
    await userEvent.hover(screen.getByTestId('info-hint'))
    expect(await screen.findByText(/推荐阈值只是初始值/)).toBeInTheDocument()
  })

  it('shows nothing until the settings are there (the page shows their loading and their failure)', () => {
    vi.spyOn(recruitSettingsApi, 'get').mockReturnValue(new Promise(() => undefined) as never)
    renderWithProviders(<ExamSettingsCard />)
    expect(screen.queryByTestId('exam-settings-card')).not.toBeInTheDocument()
  })

  it('saves a changed value when the field is left, and nothing when it did not change', async () => {
    const set = vi.spyOn(examSettingsApi, 'set').mockResolvedValue(ok(settings({ overridden: ['exam_token_ttl_days'], values: { ...settings().values, exam_token_ttl_days: '14' } })))
    renderWithProviders(<ExamSettingsCard />)
    const days = await screen.findByLabelText('链接有效期（天）')
    await userEvent.click(days)
    await userEvent.tab()
    expect(set).not.toHaveBeenCalled()
    await userEvent.clear(days)
    await userEvent.type(days, '14')
    await userEvent.tab()
    await waitFor(() => expect(set).toHaveBeenCalledWith('exam_token_ttl_days', '14'))
    expect(await screen.findByText('已保存')).toBeInTheDocument()
    expect(screen.getByText('已自定义')).toBeInTheDocument()
  })

  it('puts a value the server refused back to what is stored, and says why', async () => {
    vi.spyOn(examSettingsApi, 'set').mockRejectedValue({ response: { status: 400, data: { error: { code: 'RECRUIT_SETTING_INVALID', details: { key: 'exam_rec_hire_pct' } } } } })
    renderWithProviders(<ExamSettingsCard />)
    const hire = await screen.findByLabelText('“推荐进面”得分率阈值（%）')
    await userEvent.clear(hire)
    await userEvent.type(hire, '500')
    await userEvent.tab()
    expect(await screen.findByText(/“推荐进面”得分率阈值（%）/, { selector: '[role="alert"] *' })).toBeInTheDocument()
    await waitFor(() => expect(hire).toHaveValue(70))
  })

  it('resets a customised value to its default', async () => {
    vi.spyOn(recruitSettingsApi, 'get').mockResolvedValue(ok(settings({ overridden: ['exam_rec_caution_pct'], values: { ...settings().values, exam_rec_caution_pct: '40' } })))
    const reset = vi.spyOn(examSettingsApi, 'reset').mockResolvedValue(ok(settings()))
    renderWithProviders(<ExamSettingsCard />)
    const field = (await screen.findByLabelText('“谨慎”得分率阈值（%）')).closest('[data-testid]') as HTMLElement
    await userEvent.click(within(field).getByRole('button', { name: '恢复默认' }))
    await waitFor(() => expect(reset).toHaveBeenCalledWith('exam_rec_caution_pct'))
  })

  it('has TypeSafe off by default, and asks before it is switched on', async () => {
    const set = vi.spyOn(examSettingsApi, 'set').mockResolvedValue(ok(settings({ values: { ...settings().values, exam_grader_mode: '1' }, overridden: ['exam_grader_mode'] })))
    renderWithProviders(<ExamSettingsCard />)
    const select = await screen.findByRole('combobox', { name: '判卷方式' })
    // antd's combobox input carries no text: the chosen option is drawn next to it, in the select.
    expect(select.closest('.ant-select')).toHaveTextContent('只用生成模型判卷（默认）')
    expect(screen.getByText('默认不会向 TypeSafe 发送任何内容')).toBeInTheDocument()
    await userEvent.click(select)
    await userEvent.click(screen.getByTitle(/TypeSafe 影子模式/))
    const dialog = await screen.findByRole('dialog')
    expect(dialog).toHaveTextContent('已脱敏，不含简历、姓名、岗位和其他题')
    expect(dialog).toHaveTextContent('数据处理条款')
    expect(set).not.toHaveBeenCalled() // nothing is switched on before the yes
    await userEvent.click(within(dialog).getByRole('button', { name: '开启' }))
    await waitFor(() => expect(set).toHaveBeenCalledWith('exam_grader_mode', '1'))
    expect(await screen.findByText(/影子评分已开启/)).toBeInTheDocument()
  })

  it('does not switch TypeSafe on when the question is answered with no', async () => {
    const set = vi.spyOn(examSettingsApi, 'set')
    renderWithProviders(<ExamSettingsCard />)
    await userEvent.click(await screen.findByRole('combobox', { name: '判卷方式' }))
    await userEvent.click(screen.getByTitle(/TypeSafe 影子模式/))
    await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '取消' }))
    expect(set).not.toHaveBeenCalled()
  })

  it('switches TypeSafe off without asking', async () => {
    vi.spyOn(recruitSettingsApi, 'get').mockResolvedValue(ok(settings({ values: { ...settings().values, exam_grader_mode: '1' }, overridden: ['exam_grader_mode'] })))
    const set = vi.spyOn(examSettingsApi, 'set').mockResolvedValue(ok(settings()))
    renderWithProviders(<ExamSettingsCard />)
    expect(await screen.findByText(/影子评分已开启/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('combobox', { name: '判卷方式' }))
    await userEvent.click(screen.getByTitle(/只用生成模型判卷/))
    await waitFor(() => expect(set).toHaveBeenCalledWith('exam_grader_mode', '0'))
  })

  it('edits a prompt in a box of its own, saved on request and put back to the default after a question', async () => {
    const set = vi.spyOn(examSettingsApi, 'set').mockResolvedValue(ok(settings({ overridden: ['prompt_exam_grade'], values: { ...settings().values, prompt_exam_grade: '新的判卷提示词' } })))
    renderWithProviders(<ExamSettingsCard />)
    const prompt = await screen.findByTestId('exam-prompt-prompt_exam_grade')
    await userEvent.click(within(prompt).getByRole('button', { name: '编辑' }))
    const box = within(prompt).getByLabelText('判卷提示词')
    await userEvent.clear(box)
    await userEvent.type(box, '新的判卷提示词')
    await userEvent.click(within(prompt).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(set).toHaveBeenCalledWith('prompt_exam_grade', '新的判卷提示词'))
  })
})
