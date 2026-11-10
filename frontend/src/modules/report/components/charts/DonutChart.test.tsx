import { beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import { renderWithProviders } from '@/test/render'
import { DonutChart } from './DonutChart'

// jsdom has no canvas, so what is checked here is the spec handed to the chart library, plus the list beside it.
interface Spec {
  angleField?: string
  colorField?: string
  innerRadius?: number
  label?: boolean
  legend?: boolean
  scale?: { color: { domain: string[]; range: string[] } }
}
const rendered: Spec[] = []

vi.mock('@ant-design/charts', () => ({
  Pie: (props: Spec) => {
    rendered.push(props)
    return <div data-testid="pie-chart" />
  },
}))

const data = [
  { name: 'junior', value: 37 },
  { name: 'mid', value: 185 },
  { name: 'senior', value: 223 },
  { name: 'staff', value: 173 },
  { name: 'expert', value: 44 },
]

describe('DonutChart', () => {
  beforeEach(() => { rendered.length = 0 })

  it('leaves a hole in the middle and writes what the parts add up to in it', () => {
    renderWithProviders(<DonutChart data={data} valueLabel={(v) => String(v)} centerCaption="总人数" />)
    expect(rendered.at(-1)!.innerRadius).toBeGreaterThan(0)
    expect(rendered.at(-1)!.angleField).toBe('value')
    expect(rendered.at(-1)!.colorField).toBe('name')
    // the parts are named in the list, which carries their numbers too
    expect(rendered.at(-1)!.label).toBe(false)
    expect(rendered.at(-1)!.legend).toBe(false)
    expect(screen.getByText('662')).toBeInTheDocument()
    expect(screen.getByText('总人数')).toBeInTheDocument()
  })

  it('gives every part its own colour, and the lumped-together one grey', () => {
    renderWithProviders(
      <DonutChart data={[...data, { name: '其他', value: 10 }]} valueLabel={(v) => String(v)} centerCaption="总人数" />,
    )
    const scale = rendered.at(-1)!.scale!.color
    expect(scale.domain).toEqual(['junior', 'mid', 'senior', 'staff', 'expert', '其他'])
    expect(new Set(scale.range).size).toBe(6)
    expect(scale.range.at(-1)).toBe('#A1A1AA')
  })

  it('names each part beside the ring, with its value and its share', () => {
    renderWithProviders(<DonutChart data={data} valueLabel={(v) => `${v} 人`} centerCaption="总人数" />)
    expect(screen.getByText('senior')).toBeInTheDocument()
    // 223 + 173 + 185 + 44 + 37
    expect(screen.getByText('223 人')).toBeInTheDocument()
    expect(screen.getByText('34%')).toBeInTheDocument()
    // a part under a tenth keeps its decimal rather than rounding to a whole percent
    expect(screen.getByText('5.6%')).toBeInTheDocument()
  })

  it('keeps a share below a whole percent from being rounded away', () => {
    renderWithProviders(
      <DonutChart data={[{ name: '全部', value: 1000 }, { name: '尾数', value: 2 }]} valueLabel={(v) => String(v)} centerCaption="总人数" />,
    )
    expect(screen.getByText('0.2%')).toBeInTheDocument()
  })

  it('says there is nothing to show instead of drawing an empty ring', () => {
    renderWithProviders(<DonutChart data={[]} valueLabel={(v) => String(v)} centerCaption="总人数" />)
    expect(screen.getByText('暂无记录')).toBeInTheDocument()
    expect(rendered).toHaveLength(0)
  })
})
