import { describe, expect, it, vi } from 'vitest'
import { fireEvent } from '@testing-library/react'
import { renderWithProviders } from '@/test/render'
import { AntDataTable } from './AntDataTable'

const columns = [
  { title: '姓名', dataIndex: 'name', key: 'name', width: 200 },
  { title: '工号', dataIndex: 'no', key: 'no', width: 120 },
]
const rows = [{ id: '1', name: '张三', no: 'E001' }]

function setup(props: Partial<React.ComponentProps<typeof AntDataTable<(typeof rows)[number]>>> = {}) {
  const rendered = renderWithProviders(
    <AntDataTable
      rows={rows}
      columns={columns}
      rowKey="id"
      total={rows.length}
      page={0}
      pageSize={20}
      onPageChange={() => {}}
      {...props}
    />,
  )
  const grip = rendered.container.querySelector('[data-resize-field="name"]')
  const widthOfColumn = (index: number) =>
    parseFloat((rendered.container.querySelectorAll('colgroup col')[index] as HTMLElement | undefined)?.style.width ?? '')
  return { ...rendered, grip, widthOfColumn }
}

describe('AntDataTable: dragging a column wider', () => {
  // MUI's grid resized columns by default and the migration lost it; the width the user leaves the
  // column at is the width it keeps, until the page is reloaded.
  it('takes the width the pointer is released at', () => {
    const { grip, widthOfColumn } = setup()
    expect(widthOfColumn(0)).toBe(200)

    fireEvent.pointerDown(grip!, { clientX: 100 })
    fireEvent.pointerMove(window, { clientX: 180 })
    fireEvent.pointerUp(window)

    expect(widthOfColumn(0)).toBe(280)
    expect(widthOfColumn(1)).toBe(120)
  })

  // A header that can no longer say what its column is about is worse than a narrow column.
  it('stops at the narrowest width a header can still be read in', () => {
    const { grip, widthOfColumn } = setup()

    fireEvent.pointerDown(grip!, { clientX: 400 })
    fireEvent.pointerMove(window, { clientX: 0 })
    fireEvent.pointerUp(window)

    expect(widthOfColumn(0)).toBe(64)
  })

  // The grip sits inside the header cell, and a header cell sorts when it is clicked.
  it('does not sort the column it resized', () => {
    const onSortChange = vi.fn()
    const sortable = columns.map((column) => ({ ...column, sorter: true }))
    const { grip, container } = setup({ columns: sortable, sort: [], onSortChange })

    fireEvent.pointerDown(grip!, { clientX: 100 })
    fireEvent.pointerMove(window, { clientX: 140 })
    fireEvent.pointerUp(window)
    fireEvent.click(container.querySelector('[data-resize-field="name"]')!)

    expect(onSortChange).not.toHaveBeenCalled()
  })
})
