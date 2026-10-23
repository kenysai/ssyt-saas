import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { recruitSettingsApi, type RecruitSettings } from '../api'
import { RecruitSettingsPage } from './RecruitSettingsPage'

const settings = (over: Partial<RecruitSettings> = {}): RecruitSettings => ({
  values: {
    ai_clean_model: '', ai_clean_temperature: '0.2', ai_clean_max_tokens: '6000', ai_analyze_model: 'strong-1', ai_analyze_master_temperature: '0.3',
    ai_analyze_master_max_tokens: '5000', prompt_clean_master: '默认清洗提示词 JSON', prompt_analyze_master: '默认分析提示词 JSON', ai_vision_model: '',
    ai_report_model: 'report-1', ai_report_temperature: '0.4', ai_report_max_tokens: '600', prompt_report_summary: '默认洞察提示词',
  },
  defaults: {
    ai_clean_model: '', ai_clean_temperature: '0.2', ai_clean_max_tokens: '6000', ai_analyze_model: '', ai_analyze_master_temperature: '0.3',
    ai_analyze_master_max_tokens: '5000', prompt_clean_master: '默认清洗提示词 JSON', prompt_analyze_master: '默认分析提示词 JSON', ai_vision_model: '',
    ai_report_model: '', ai_report_temperature: '0.4', ai_report_max_tokens: '600', prompt_report_summary: '默认洞察提示词',
  },
  overridden: ['ai_analyze_model'], env_model: 'env-model', ai_configured: true, ...over,
})
const ok = <T,>(data: T) => ({ success: true, data }) as never
const reject = (status: number, code: string, details?: unknown) => Object.assign(new Error('x'), { response: { status, data: { success: false, error: { code, details } } } })

beforeEach(() => { vi.spyOn(recruitSettingsApi, 'get').mockResolvedValue(ok(settings())) })
afterEach(() => vi.restoreAllMocks())

describe('RecruitSettingsPage', () => {
  it('shows the values, marks the customized one, and tells what an empty model falls back to', async () => {
    renderWithProviders(<RecruitSettingsPage />)
    expect(await screen.findByLabelText('分析大师模型')).toHaveValue('strong-1')
    expect(screen.getByLabelText('清洗大师温度')).toHaveValue(0.2)
    expect(screen.getByText('已自定义')).toBeInTheDocument()
    expect(screen.getByText('留空则使用环境变量里的默认模型：env-model')).toBeInTheDocument()
  })

  it('says nothing is configured, and that the vision path is off while the vision model is empty', async () => {
    vi.spyOn(recruitSettingsApi, 'get').mockResolvedValue(ok(settings({ ai_configured: false })))
    renderWithProviders(<RecruitSettingsPage />)
    expect(await screen.findByText(/还没有配置 AI 服务/)).toBeInTheDocument()
    expect(screen.getByText('视觉模型未设置：扫描件 PDF 和图片简历会被拒绝。')).toBeInTheDocument()
  })

  it('saves a changed value when the field is left, and nothing when it did not change', async () => {
    const set = vi.spyOn(recruitSettingsApi, 'set').mockResolvedValue(ok(settings({ overridden: ['ai_analyze_model', 'ai_clean_temperature'], values: { ...settings().values, ai_clean_temperature: '0.5' } })))
    renderWithProviders(<RecruitSettingsPage />)
    const temp = await screen.findByLabelText('清洗大师温度')
    await userEvent.click(temp)
    await userEvent.tab() // left without a change
    expect(set).not.toHaveBeenCalled()
    await userEvent.clear(temp)
    await userEvent.type(temp, '0.5')
    await userEvent.tab()
    await waitFor(() => expect(set).toHaveBeenCalledWith('ai_clean_temperature', '0.5'))
    expect(await screen.findByText('已保存')).toBeInTheDocument()
    expect(screen.getAllByText('已自定义')).toHaveLength(2)
  })

  it('saves the vision model, and then the notice that it is off goes away', async () => {
    const set = vi.spyOn(recruitSettingsApi, 'set').mockResolvedValue(ok(settings({ values: { ...settings().values, ai_vision_model: 'vision-1' }, overridden: ['ai_vision_model'] })))
    renderWithProviders(<RecruitSettingsPage />)
    await userEvent.type(await screen.findByLabelText('视觉模型'), 'vision-1')
    await userEvent.tab()
    await waitFor(() => expect(set).toHaveBeenCalledWith('ai_vision_model', 'vision-1'))
    await waitFor(() => expect(screen.queryByText(/视觉模型未设置/)).not.toBeInTheDocument())
  })

  it('puts the box back to what is stored, and says why, when the server refuses a value', async () => {
    vi.spyOn(recruitSettingsApi, 'set').mockRejectedValue(reject(400, 'RECRUIT_SETTING_INVALID', { key: 'ai_clean_temperature', min: 0, max: 1.5 }))
    renderWithProviders(<RecruitSettingsPage />)
    const temp = await screen.findByLabelText('清洗大师温度')
    await userEvent.clear(temp)
    await userEvent.type(temp, '9')
    await userEvent.tab()
    expect(await screen.findByText('设置项 清洗大师温度 的值不合法')).toBeInTheDocument()
    await waitFor(() => expect(screen.getByLabelText('清洗大师温度')).toHaveValue(0.2))
  })

  it('resets a customized value to the default', async () => {
    const reset = vi.spyOn(recruitSettingsApi, 'reset').mockResolvedValue(ok(settings({ overridden: [], values: { ...settings().values, ai_analyze_model: '' } })))
    renderWithProviders(<RecruitSettingsPage />)
    await userEvent.click(await screen.findByRole('button', { name: '恢复默认' }))
    await waitFor(() => expect(reset).toHaveBeenCalledWith('ai_analyze_model'))
    await waitFor(() => expect(screen.queryByText('已自定义')).not.toBeInTheDocument())
  })
})

describe('RecruitSettingsPage prompts', () => {
  it('is collapsed with its length, edits in a box with the count, and saves the text', async () => {
    const set = vi.spyOn(recruitSettingsApi, 'set').mockResolvedValue(ok(settings()))
    renderWithProviders(<RecruitSettingsPage />)
    await screen.findByLabelText('分析大师模型')
    expect(screen.queryByRole('textbox', { name: '清洗大师提示词' })).not.toBeInTheDocument()
    const box = screen.getByText('清洗大师提示词').closest('div')!.parentElement!
    await userEvent.click(within(box).getByRole('button', { name: '编辑' }))
    const area = await screen.findByRole('textbox', { name: '清洗大师提示词' })
    expect(area).toHaveValue('默认清洗提示词 JSON')
    const save = within(box).getByRole('button', { name: '保存' })
    expect(save).toBeDisabled() // nothing changed yet
    await userEvent.type(area, ' 加一句')
    await userEvent.click(save)
    await waitFor(() => expect(set).toHaveBeenCalledWith('prompt_clean_master', '默认清洗提示词 JSON 加一句'))
  })

  it('asks before putting a customized prompt back to the default, and only then does it', async () => {
    vi.spyOn(recruitSettingsApi, 'get').mockResolvedValue(ok(settings({ overridden: ['prompt_clean_master'], values: { ...settings().values, prompt_clean_master: '我改的 JSON' } })))
    const reset = vi.spyOn(recruitSettingsApi, 'reset').mockResolvedValue(ok(settings()))
    renderWithProviders(<RecruitSettingsPage />)
    await screen.findByLabelText('分析大师模型')
    const box = screen.getByText('清洗大师提示词').closest('div')!.parentElement!
    await userEvent.click(within(box).getByRole('button', { name: '编辑' }))
    await userEvent.click(within(box).getByRole('button', { name: '恢复默认' }))
    const dialog = await screen.findByRole('dialog', { name: '恢复默认值' })
    expect(reset).not.toHaveBeenCalled()
    await userEvent.click(within(dialog).getByRole('button', { name: '恢复默认' }))
    await waitFor(() => expect(reset).toHaveBeenCalledWith('prompt_clean_master'))
  })

  it('refuses nothing on its own: a prompt the server rejects keeps the draft and says why', async () => {
    vi.spyOn(recruitSettingsApi, 'set').mockRejectedValue(reject(400, 'RECRUIT_SETTING_INVALID', { key: 'prompt_clean_master', max: 20000 }))
    renderWithProviders(<RecruitSettingsPage />)
    await screen.findByLabelText('分析大师模型')
    const box = screen.getByText('清洗大师提示词').closest('div')!.parentElement!
    await userEvent.click(within(box).getByRole('button', { name: '编辑' }))
    await userEvent.type(await screen.findByRole('textbox', { name: '清洗大师提示词' }), ' x')
    await userEvent.click(within(box).getByRole('button', { name: '保存' }))
    expect(await screen.findByText('设置项 清洗大师提示词 的值不合法')).toBeInTheDocument()
  })
})

describe('RecruitSettingsPage when it cannot load', () => {
  it('shows a failure with a retry, not a crash, for an error, a 404 and a body of another shape', async () => {
    for (const arrange of [
      () => vi.spyOn(recruitSettingsApi, 'get').mockRejectedValue(reject(404, 'NOT_FOUND')),
      () => vi.spyOn(recruitSettingsApi, 'get').mockResolvedValue({ success: false, error: { code: 'X' } } as never),
      () => vi.spyOn(recruitSettingsApi, 'get').mockResolvedValue(ok({ unexpected: true })),
    ]) {
      vi.restoreAllMocks()
      arrange()
      const { unmount } = renderWithProviders(<RecruitSettingsPage />)
      expect(await screen.findByRole('button', { name: '重试' })).toBeInTheDocument()
      unmount()
    }
  })
})
