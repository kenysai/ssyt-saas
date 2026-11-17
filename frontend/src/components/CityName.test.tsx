import { render, screen } from '@testing-library/react'
import i18n from 'i18next'
import { afterEach, describe, expect, it } from 'vitest'
import { CityName } from './CityName'
import { cityLabel } from './cityLabel'

// The language is what the helper reads (no bundle is needed for it), so the test drives i18next itself and puts it
// back: every other test in the run starts from the Chinese the setup installs.
afterEach(async () => { await i18n.changeLanguage('zh') })

describe('cityLabel', () => {
  it('names a city the way the dictionary does in the language of the screen', async () => {
    expect(cityLabel('浙江 / 杭州', 'Zhejiang / Hangzhou', '')).toBe('浙江 / 杭州')
    await i18n.changeLanguage('en')
    expect(cityLabel('浙江 / 杭州', 'Zhejiang / Hangzhou', '')).toBe('Zhejiang / Hangzhou')
  })

  it('keeps the Chinese name when there is no English one (a dictionary row the English column leaves blank)', async () => {
    await i18n.changeLanguage('en')
    expect(cityLabel('浙江 / 杭州', '', '')).toBe('浙江 / 杭州')
    expect(cityLabel('浙江 / 杭州', null, '')).toBe('浙江 / 杭州')
    expect(cityLabel('浙江 / 杭州', '   ', '')).toBe('浙江 / 杭州')
  })

  it('shows the hand-typed city when the row has no dictionary one', async () => {
    // 其他（手填）is one channel or the other, so a typed city comes alone - in both languages
    expect(cityLabel(null, null, '伦敦')).toBe('伦敦')
    await i18n.changeLanguage('en')
    expect(cityLabel('', '', '伦敦')).toBe('伦敦')
  })

  it('is empty when the row has no city at all, so the caller decides what emptiness looks like', () => {
    expect(cityLabel(null, null, '')).toBe('')
    expect(cityLabel(undefined, undefined, undefined)).toBe('')
    expect(cityLabel('  ', '  ', '  ')).toBe('')
  })
})

describe('CityName', () => {
  it('shows the name of the screen language, with the Chinese one in the tooltip of an English page', async () => {
    await i18n.changeLanguage('en')
    render(<CityName name="浙江 / 杭州" nameEn="Zhejiang / Hangzhou" text="" />)
    expect(screen.getByText('Zhejiang / Hangzhou')).toHaveAttribute('title', '浙江 / 杭州')
  })

  it('says nothing more in Chinese, where the shown name is already the Chinese one', () => {
    render(<CityName name="浙江 / 杭州" nameEn="Zhejiang / Hangzhou" text="" />)
    expect(screen.getByText('浙江 / 杭州')).not.toHaveAttribute('title')
  })

  it('shows a typed city as it was written, and a dash when the row has no city', () => {
    const { unmount } = render(<CityName name={null} nameEn={null} text="伦敦" />)
    expect(screen.getByText('伦敦')).not.toHaveAttribute('title')
    unmount()
    render(<CityName name={null} nameEn={null} text="" />)
    expect(screen.getByText('-')).toBeInTheDocument()
  })
})
