import { describe, expect, it, beforeEach } from 'vitest'
import { render, screen } from '@testing-library/react'
import { Table, Td, Th } from './index'
import { resetSxCache } from './css'

beforeEach(() => resetSxCache())

describe('native table', () => {
  it('keeps the header and body roles a table is found by', () => {
    render(
      <Table>
        <thead>
          <tr>
            <Th>姓名</Th>
            <Th align="right">数量</Th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <Td>张三</Td>
            <Td align="right">3</Td>
          </tr>
        </tbody>
      </Table>,
    )

    const table = screen.getByRole('table')
    expect(table.tagName).toBe('TABLE')
    expect(screen.getByRole('columnheader', { name: '姓名' })).toHaveAttribute('scope', 'col')
    expect(screen.getByRole('cell', { name: '3' })).toBeInTheDocument()
  })

  it('lays the cells out on the antd table rhythm', () => {
    render(
      <Table>
        <tbody>
          <tr>
            <Td>值</Td>
          </tr>
        </tbody>
      </Table>,
    )

    const cell = screen.getByRole('cell', { name: '值' })
    const style = document.querySelector('style[data-ui-styles]')?.textContent ?? ''
    expect(cell.className).not.toBe('')
    expect(style).toContain('padding:12px')
    expect(style).toContain('border-bottom:1px solid')
  })
})
