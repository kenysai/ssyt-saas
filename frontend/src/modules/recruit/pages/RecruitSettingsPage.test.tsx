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

const modelList = (ids = ['claude-sonnet-5', 'deepseek-v4-flash', 'qwen3.6-plus']) => ok({ models: ids.map((id) => ({ id })), default_model: 'env-model', fetched_at: '2026-01-01T00:00:00Z' })

beforeEach(() => {
  vi.spyOn(recruitSettingsApi, 'get').mockResolvedValue(ok(settings()))
  vi.spyOn(recruitSettingsApi, 'models').mockResolvedValue(modelList())
})
afterEach(() => vi.restoreAllMocks())

describe('RecruitSettingsPage', () => {
  it('shows the values, marks the customized one, and tells what an empty model falls back to', async () => {
    renderWithProviders(<RecruitSettingsPage />)
    expect(await screen.findByLabelText('分析大师模型')).toHaveValue('strong-1')
    expect(screen.getByLabelText('清洗大师温度')).toHaveValue(0.2)
    expect(screen.getByText('已自定义')).toBeInTheDocument()
    expect(screen.getAllByText('留空使用环境默认：env-model').length).toBeGreaterThan(0)
  })

  it('says nothing is configured, and that the vision path is off only when there is no model at all (no vision model, no AI_MODEL)', async () => {
    vi.spyOn(recruitSettingsApi, 'get').mockResolvedValue(ok(settings({ ai_configured: false, env_model: '' })))
    renderWithProviders(<RecruitSettingsPage />)
    expect(await screen.findByText(/还没有配置 AI 服务/)).toBeInTheDocument()
    expect(screen.getByText(/没有可用的模型：扫描件 PDF 和图片简历会被拒绝/)).toBeInTheDocument()
  })

  it('does not call the vision path off while the environment has a default model: an empty vision model uses it', async () => {
    renderWithProviders(<RecruitSettingsPage />)
    await screen.findByLabelText('视觉模型')
    expect(screen.queryByText(/没有可用的模型/)).not.toBeInTheDocument()
    expect(within(screen.getByTestId('param-ai_vision_model')).getByText('留空使用环境默认：env-model')).toBeInTheDocument()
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

  it('saves a typed vision model, and then the notice that nothing is available goes away', async () => {
    vi.spyOn(recruitSettingsApi, 'get').mockResolvedValue(ok(settings({ env_model: '' })))
    const set = vi.spyOn(recruitSettingsApi, 'set').mockResolvedValue(ok(settings({ env_model: '', values: { ...settings().values, ai_vision_model: 'vision-1' }, overridden: ['ai_vision_model'] })))
    renderWithProviders(<RecruitSettingsPage />)
    await userEvent.type(await screen.findByLabelText('视觉模型'), 'vision-1')
    await userEvent.tab()
    await waitFor(() => expect(set).toHaveBeenCalledWith('ai_vision_model', 'vision-1'))
    await waitFor(() => expect(screen.queryByText(/没有可用的模型/)).not.toBeInTheDocument())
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

describe('RecruitSettingsPage model pickers', () => {
  // antd keeps a hidden listbox (role="option") for screen readers and draws the items that take the click next to
  // it; an item carries its text as the title. So the list is read from the items, and chosen by title.
  const optionTitles = () => Array.from(document.querySelectorAll('.ant-select-item-option')).map((o) => o.getAttribute('title'))

  it('offers the gateway models in a searchable list and saves the chosen one once', async () => {
    const set = vi.spyOn(recruitSettingsApi, 'set').mockResolvedValue(ok(settings({ values: { ...settings().values, ai_clean_model: 'deepseek-v4-flash' }, overridden: ['ai_analyze_model', 'ai_clean_model'] })))
    renderWithProviders(<RecruitSettingsPage />)
    const box = await screen.findByLabelText('清洗大师模型')
    await userEvent.click(box)
    await waitFor(() => expect(optionTitles()).toEqual(['claude-sonnet-5', 'deepseek-v4-flash', 'qwen3.6-plus']))
    await userEvent.type(box, 'deep') // searching narrows the list
    await waitFor(() => expect(optionTitles()).toEqual(['deepseek-v4-flash']))
    await userEvent.click(screen.getByTitle('deepseek-v4-flash'))
    await waitFor(() => expect(set).toHaveBeenCalledWith('ai_clean_model', 'deepseek-v4-flash'))
    await userEvent.tab() // leaving the box does not save it a second time
    expect(set).toHaveBeenCalledTimes(1)
    expect(recruitSettingsApi.models).toHaveBeenCalledTimes(1) // one list read, shared by every model box
  })

  it('clearing a customized model puts the default back (it resets, it does not save an empty value)', async () => {
    const set = vi.spyOn(recruitSettingsApi, 'set')
    const reset = vi.spyOn(recruitSettingsApi, 'reset').mockResolvedValue(ok(settings({ overridden: [], values: { ...settings().values, ai_analyze_model: '' } })))
    renderWithProviders(<RecruitSettingsPage />)
    const box = await screen.findByLabelText('分析大师模型')
    await userEvent.clear(box)
    await userEvent.tab()
    await waitFor(() => expect(reset).toHaveBeenCalledWith('ai_analyze_model'))
    expect(set).not.toHaveBeenCalled()
    await waitFor(() => expect(screen.getByLabelText('分析大师模型')).toHaveValue(''))
  })

  it('keeps a model that is typed by hand even when the list does not have it', async () => {
    const set = vi.spyOn(recruitSettingsApi, 'set').mockResolvedValue(ok(settings()))
    renderWithProviders(<RecruitSettingsPage />)
    await userEvent.type(await screen.findByLabelText('清洗大师模型'), 'my-private-model')
    await userEvent.tab()
    await waitFor(() => expect(set).toHaveBeenCalledWith('ai_clean_model', 'my-private-model'))
  })

  it('says the list could not be read, and still lets a model be typed and saved', async () => {
    vi.spyOn(recruitSettingsApi, 'models').mockRejectedValue(reject(502, 'RECRUIT_AI_MODELS_UNAVAILABLE'))
    const set = vi.spyOn(recruitSettingsApi, 'set').mockResolvedValue(ok(settings()))
    renderWithProviders(<RecruitSettingsPage />)
    const box = await screen.findByLabelText('清洗大师模型')
    expect(await within(screen.getByTestId('param-ai_clean_model')).findByText(/暂时无法获取模型列表，仍可手动输入模型名称/)).toBeInTheDocument()
    expect(box).toBeEnabled()
    await userEvent.type(box, 'typed-model')
    await userEvent.tab()
    await waitFor(() => expect(set).toHaveBeenCalledWith('ai_clean_model', 'typed-model'))
  })

  it('does not block the page while the list is loading', async () => {
    vi.spyOn(recruitSettingsApi, 'models').mockReturnValue(new Promise(() => {}) as never)
    renderWithProviders(<RecruitSettingsPage />)
    expect(await screen.findByLabelText('清洗大师模型')).toBeEnabled()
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
