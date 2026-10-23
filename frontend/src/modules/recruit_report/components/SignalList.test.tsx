import { describe, expect, it } from 'vitest'
import { screen } from '@testing-library/react'
import { renderWithProviders } from '@/test/render'
import type { Signal, SignalCode } from '../api'
import { SignalList } from './SignalList'

const signal = (code: SignalCode, numbers: Record<string, number>): Signal => ({ code, ...numbers } as Signal)

describe('SignalList', () => {
  it('says there are no signals when the list is empty', () => {
    renderWithProviders(<SignalList signals={[]} />)
    expect(screen.getByText(/本期没有需要特别留意的异常信号/)).toBeInTheDocument()
  })

  it('shows each signal in the words of its code, with the numbers that explain it', () => {
    const signals = [
      signal('INTERVIEW_PASS_LOW', { cur: 55, cur_n: 20, base: 70, base_n: 120 }),
      signal('NO_SHOW_HIGH', { cur: 15, cur_n: 20, base: 3, base_n: 100 }),
    ]
    renderWithProviders(<SignalList signals={signals} />)
    expect(screen.getByText(/面试通过率明显偏低/)).toBeInTheDocument()
    expect(screen.getByText(/本期 55.0%.*20 场.*此前.*70.0%.*120 场/)).toBeInTheDocument()
    expect(screen.getByText(/面试爽约率明显偏高/)).toBeInTheDocument()
  })

  it('always shows the fixed title', () => {
    renderWithProviders(<SignalList signals={[]} />)
    expect(screen.getByText('值得留意')).toBeInTheDocument()
  })

  it('uses the fill-in the backend sent when it is a count, not a rate', () => {
    const sig = signal('INTAKE_DROP', { cur: 5, base: 18, cur_n: 0, base_n: 0 })
    renderWithProviders(<SignalList signals={[sig]} />)
    expect(screen.getByText(/本期 5 份，此前.*平均 18.0 份/)).toBeInTheDocument()
  })
})
