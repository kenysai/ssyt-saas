import { beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import { renderWithProviders } from '@/test/render'
import { CategoryBarChart } from './CategoryBarChart'

// jsdom has no canvas, so what is checked here is the spec handed to the chart library.
interface Spec {
  xField?: string
  yField?: string
  coordinate?: { transform: { type: string }[] }
  axis?: { x: Record<string, unknown>; y: Record<string, unknown> }
  label?: { text: (datum: { name: string; value: number }) => string; position: string }
  insetRight?: number
}
const rendered: { component: string; props: Spec }[] = []

vi.mock('@ant-design/charts', () => ({
  Bar: (props: Spec) => {
    rendered.push({ component: 'Bar', props })
    return <div data-testid="bar-chart" />
  },
  Column: (props: Spec) => {
    rendered.push({ component: 'Column', props })
    return <div data-testid="column-chart" />
  },
}))

const data = [
  { name: '研发工程师', value: 439 },
  { name: '质量保障工程师', value: 129 },
]

describe('CategoryBarChart', () => {
  beforeEach(() => { rendered.length = 0 })

  // The categories are the axis the bars start from, the values are the one they grow along. Swapping
  // the two leaves the names rotated and clipped along the bottom edge with the raw values up the side.
  it('puts the categories on the axis the bars start from, whichever way round the chart is', () => {
    const { unmount } = renderWithProviders(<CategoryBarChart data={data} horizontal />)
    const spec = rendered.at(-1)!.props
    expect(rendered.at(-1)!.component).toBe('Column')
    expect(spec.xField).toBe('name')
    expect(spec.yField).toBe('value')
    expect(spec.coordinate?.transform).toEqual([{ type: 'transpose' }])
    // category axis carries no line, tick or grid; the value axis carries the grid
    expect(spec.axis?.x.grid).toBeUndefined()
    expect(spec.axis?.y.grid).toBe(true)
    unmount()

    rendered.length = 0
    renderWithProviders(<CategoryBarChart data={data} />)
    const upright = rendered.at(-1)!.props
    expect(upright.coordinate).toBeUndefined()
    expect(upright.axis?.x).not.toHaveProperty('grid')
    expect(upright.axis?.y).toMatchObject({ grid: true })
  })

  it('writes the value at the end of the bar only when the caller asks it to', () => {
    const { unmount } = renderWithProviders(<CategoryBarChart data={data} horizontal />)
    expect(rendered.at(-1)!.props.label).toBeUndefined()
    unmount()

    rendered.length = 0
    renderWithProviders(<CategoryBarChart data={data} horizontal valueLabel={(v) => `${v} FTE`} />)
    const spec = rendered.at(-1)!.props
    expect(spec.label?.text({ name: '研发工程师', value: 439 })).toBe('439 FTE')
    expect(spec.label?.position).toBe('right')
    // the label is drawn past the bar, so the value axis must stop short of the frame
    expect(spec.insetRight).toBeGreaterThan(0)
  })

  it('says there is nothing to show instead of drawing an empty chart', () => {
    renderWithProviders(<CategoryBarChart data={[]} />)
    expect(screen.getByText('暂无记录')).toBeInTheDocument()
    expect(rendered).toHaveLength(0)
  })
})
