import { describe, expect, it } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { InfoHint } from './InfoHint'

describe('InfoHint', () => {
  it('keeps its explanation in a tooltip until hovered', async () => {
    renderWithProviders(<InfoHint title="这段说明只在悬停时出现" />)
    expect(screen.queryByText('这段说明只在悬停时出现')).not.toBeInTheDocument()

    await userEvent.hover(screen.getByTestId('info-hint'))
    expect(await screen.findByText('这段说明只在悬停时出现')).toBeInTheDocument()
  })
})
