import { useState } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { districtApi, type District } from '@/modules/district/api'
import { CityField } from './CityField'
import { CITY_NONE, CITY_OTHER, EMPTY_CITY, cityFields, type CityValue } from './cityValue'

// The dictionary as the API answers it: provinces, the cities under them, and a municipality with no cities of its own.
const districts: District[] = [
  { code: '110000', name: '北京', en_name: 'Beijing', level: 1, parent_code: null },
  { code: '330000', name: '浙江', en_name: 'Zhejiang', level: 1, parent_code: null },
  { code: '330100', name: '杭州', en_name: 'Hangzhou', level: 2, parent_code: '330000' },
  { code: '330200', name: '宁波', en_name: 'Ningbo', level: 2, parent_code: '330000' },
  { code: '440000', name: '广东', en_name: 'Guangdong', level: 1, parent_code: null },
  { code: '440100', name: '广州', en_name: 'Guangzhou', level: 2, parent_code: '440000' },
  // the English column is empty for the names that read better in their own language
  { code: '810000', name: '香港', en_name: '', level: 1, parent_code: null },
]

beforeEach(() => {
  vi.spyOn(districtApi, 'list').mockResolvedValue({ success: true, data: districts })
})
afterEach(() => vi.restoreAllMocks())

function Field({ initial = EMPTY_CITY, onChange, includeNone, disabled }: {
  initial?: CityValue
  onChange?: (value: CityValue) => void
  includeNone?: boolean
  disabled?: boolean
}) {
  const [value, setValue] = useState<CityValue>(initial)
  return (
    <CityField
      label="Base地"
      value={value}
      includeNone={includeNone}
      disabled={disabled}
      onChange={(next) => { setValue(next); onChange?.(next) }}
    />
  )
}

const picker = () => screen.getByRole('combobox', { name: 'Base地' })
const openPicker = async () => { await userEvent.click(picker()) }
// One row of the open panel, found by the name it carries in its title (the accessible name of a province also holds
// the icon that says it opens a column).
const option = (name: string) => screen.getByTitle(name)
const otherInput = () => screen.getByRole('textbox', { name: '其他城市' })
// The chosen value is drawn in the box around the input: the input itself only carries what is being searched for.
const box = () => document.querySelector('.ant-cascader') as HTMLElement

describe('CityField', () => {
  it('walks 省 → 市 and stores the code of the city', async () => {
    const onChange = vi.fn()
    renderWithProviders(<Field onChange={onChange} />)
    await openPicker()
    await userEvent.click(option('浙江'))
    await userEvent.click(await screen.findByTitle('杭州'))
    await waitFor(() => expect(onChange).toHaveBeenLastCalledWith({ code: '330100', text: '' }))
    // what a list shows is the name, not the code
    expect(box()).toHaveTextContent('浙江 / 杭州')
    // a code is the answer: the box for 其他（手填）is gone
    expect(screen.queryByRole('textbox', { name: '其他城市' })).not.toBeInTheDocument()
  })

  it('opens on a click on its box, whatever the test drives it with', async () => {
    renderWithProviders(<Field />)
    fireEvent.mouseDown(picker())
    expect(await screen.findByTitle('浙江')).toBeInTheDocument()
  })

  it('stops at the province: a municipality is selectable on its own', async () => {
    const onChange = vi.fn()
    renderWithProviders(<Field onChange={onChange} />)
    await openPicker()
    await userEvent.click(option('香港'))
    await waitFor(() => expect(onChange).toHaveBeenLastCalledWith({ code: '810000', text: '' }))
    expect(box()).toHaveTextContent('香港')
  })

  it('shows the text box only once 其他（手填）is chosen', async () => {
    const onChange = vi.fn()
    renderWithProviders(<Field onChange={onChange} />)
    // an empty field offers the picker alone: nothing to type into before 其他 is chosen
    expect(screen.queryByRole('textbox', { name: '其他城市' })).not.toBeInTheDocument()

    await openPicker()
    await userEvent.click(option('其他（手填）'))
    const text = await screen.findByRole('textbox', { name: '其他城市' })
    expect(box()).toHaveTextContent('其他（手填）') // the choice shows in the picker itself
    await userEvent.type(text, '  火星基地 ')
    await waitFor(() => expect(onChange).toHaveBeenLastCalledWith({ code: CITY_OTHER, text: '  火星基地 ' }))
    // One answer, two sides: what the server is sent is the trimmed text, and no code at all.
    expect(cityFields({ code: CITY_OTHER, text: '  火星基地 ' })).toEqual({ base_city: '火星基地' })
    expect(text).toHaveValue('  火星基地 ')
  })

  it('drops the typed text when a district is picked, and keeps it when 其他 is picked', async () => {
    const onChange = vi.fn()
    renderWithProviders(<Field initial={{ code: CITY_OTHER, text: '成都' }} onChange={onChange} />)
    await openPicker()
    await userEvent.click(option('浙江'))
    await userEvent.click(await screen.findByTitle('宁波'))
    await waitFor(() => expect(onChange).toHaveBeenLastCalledWith({ code: '330200', text: '' }))

    await openPicker()
    await userEvent.click(option('其他（手填）'))
    await waitFor(() => expect(onChange).toHaveBeenLastCalledWith({ code: CITY_OTHER, text: '' }))
    expect(otherInput()).toHaveValue('')
  })

  it('says when the dictionary could not be loaded, and offers a retry that fills it', async () => {
    const list = vi.mocked(districtApi.list)
    list.mockRejectedValueOnce(new Error('offline'))
    renderWithProviders(<Field />)

    expect(await screen.findByText(/城市字典加载失败/)).toBeInTheDocument()
    // a picker that holds only 其他（手填） would read as "there are no cities", so it is disabled while the list is missing
    expect(picker()).toBeDisabled()
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    await waitFor(() => expect(picker()).toBeEnabled())
    await openPicker()
    expect(await screen.findByTitle('浙江')).toBeInTheDocument()
  })

  it('shows the name of the district it was given', async () => {
    renderWithProviders(<Field initial={{ code: '330100', text: '' }} />)
    await waitFor(() => expect(box()).toHaveTextContent('浙江 / 杭州'))
    expect(screen.queryByRole('textbox', { name: '其他城市' })).not.toBeInTheDocument()
  })

  it('offers 「未填」 as a value of its own when the caller asks for it', async () => {
    const onChange = vi.fn()
    renderWithProviders(<Field includeNone onChange={onChange} />)
    await openPicker()
    await userEvent.click(option('无数据'))
    await waitFor(() => expect(onChange).toHaveBeenLastCalledWith({ code: CITY_NONE, text: '' }))
    expect(box()).toHaveTextContent('无数据')
    // 未填 is neither a district nor a typed city: it is not sent as either
    expect(cityFields({ code: CITY_NONE, text: '' }, true)).toEqual({ district_code: null, base_city: '' })
  })

  it('keeps 「未填」 out of the rows a form offers', async () => {
    renderWithProviders(<Field />)
    await openPicker()
    expect(screen.queryByTitle('无数据')).not.toBeInTheDocument()
    expect(option('其他（手填）')).toBeInTheDocument()
  })

  it('searches by name', async () => {
    renderWithProviders(<Field />)
    await openPicker()
    await userEvent.type(picker(), '宁波')
    // the whole path of the match is what the panel draws, with the matched words marked
    const hit = await screen.findByRole('menuitemcheckbox', { name: '浙江 / 宁波' })
    expect(hit).toHaveTextContent('浙江 / 宁波')
    expect(screen.queryByRole('menuitemcheckbox', { name: /杭州/ })).not.toBeInTheDocument()
  })

  it('clears itself and can be disabled', async () => {
    const onChange = vi.fn()
    renderWithProviders(<Field initial={{ code: '330100', text: '' }} onChange={onChange} />)
    await userEvent.click(document.querySelector('.ant-cascader .ant-select-clear') as HTMLElement)
    await waitFor(() => expect(onChange).toHaveBeenLastCalledWith(EMPTY_CITY))
    expect(picker()).toHaveValue('')

    renderWithProviders(<Field disabled />)
    expect(screen.getAllByRole('combobox', { name: 'Base地' }).at(-1)).toBeDisabled()
  })

  it('sends a district code, or a text, never both', () => {
    expect(cityFields({ code: '330100', text: '' })).toEqual({ district_code: '330100' })
    expect(cityFields({ code: CITY_OTHER, text: '成都' })).toEqual({ base_city: '成都' })
    expect(cityFields({ code: CITY_OTHER, text: '  ' })).toEqual({})
    // an edit says "no Base地" by sending the empty pair; a create says it by sending nothing
    expect(cityFields({ code: CITY_OTHER, text: '' }, true)).toEqual({ district_code: null, base_city: '' })
  })

  it('offers the English name in the English interface, and the Chinese one where there is none', async () => {
    // The app's own i18n: the English bundle is not loaded by the test setup, only Chinese (as in utils/list.test.ts).
    const { default: i18n } = await import('i18next')
    const { default: en } = await import('@/locales/en.json')
    i18n.addResourceBundle('en', 'translation', en, true, true)
    await i18n.changeLanguage('en')
    try {
      renderWithProviders(<Field />)
      await openPicker()
      expect(await screen.findByTitle('Zhejiang')).toBeInTheDocument()
      // 香港 has no English name, so the Chinese one is offered rather than an empty row
      expect(screen.getByTitle('香港')).toBeInTheDocument()
    } finally {
      await i18n.changeLanguage('zh')
    }
  })
})
