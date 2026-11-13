import { describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { DataTable } from './DataTable'

describe('DataTable', () => {
  const columns = [
    { field: 'name', headerName: '姓名', width: 120 },
    { field: 'actions', headerName: '操作', width: 120 },
  ]
  const rows = [{ id: 1, name: '张三', actions: '操作项' }]

  it('offers 20, 50 and 100 rows a page', async () => {
    const { container } = renderWithProviders(
      <DataTable rows={rows} columns={columns} rowCount={40} paginationMode="server" />,
    )

    const sizeChanger = container.querySelector('.ant-pagination-options .ant-select') as HTMLElement
    await userEvent.click(sizeChanger)
    await waitFor(() =>
      expect(Array.from(document.querySelectorAll('.ant-select-item-option')).map((o) => Number.parseInt(o.getAttribute('title') ?? '', 10))).toEqual([20, 50, 100]),
    )
  })

  it('uses the active language for the pager and keeps the app no-records text', () => {
    const { unmount } = renderWithProviders(<DataTable rows={rows} columns={columns} />)
    expect(screen.getByText('共 1 条')).toBeInTheDocument()
    expect(screen.queryByText(/items/)).not.toBeInTheDocument()
    unmount()

    renderWithProviders(<DataTable rows={[]} columns={columns} />)
    expect(screen.getByText('无记录')).toBeInTheDocument()
  })

  it('populates selection.ids with explicit row IDs when clicking the header select-all checkbox', async () => {
    const onSelectionChange = vi.fn()
    renderWithProviders(
      <DataTable
        rows={[
          { id: 101, name: '张三', actions: '操作项' },
          { id: 102, name: '李四', actions: '操作项' },
        ]}
        columns={columns}
        checkboxSelection
        onRowSelectionModelChange={onSelectionChange}
      />,
    )

    const checkboxes = screen.getAllByRole('checkbox')
    // First checkbox is the header "Select all rows" checkbox
    await userEvent.click(checkboxes[0])
    expect(onSelectionChange).toHaveBeenCalledWith(
      expect.objectContaining({
        type: 'include',
        ids: new Set([101, 102]),
      }),
    )
  })

  it('reports a zero-based page when the pager moves to the second page', async () => {
    const onPageChange = vi.fn()
    renderWithProviders(
      <DataTable
        rows={rows}
        columns={columns}
        rowCount={40}
        paginationMode="server"
        paginationModel={{ page: 0, pageSize: 20 }}
        onPaginationModelChange={onPageChange}
      />,
    )

    await userEvent.click(within(screen.getByTitle('2')).getByText('2'))
    expect(onPageChange).toHaveBeenCalledWith({ page: 1, pageSize: 20 })
  })

  it('asks for the clicked column in the shape the pages store', async () => {
    const onSortChange = vi.fn()
    renderWithProviders(
      <DataTable
        rows={rows}
        columns={columns}
        sortingMode="server"
        sortModel={[]}
        onSortModelChange={onSortChange}
      />,
    )

    await userEvent.click(screen.getByRole('columnheader', { name: '姓名' }))
    expect(onSortChange).toHaveBeenCalledWith([{ field: 'name', sort: 'asc' }])
  })

  it('invokes onRowClick when clicking a regular cell, but ignores clicks inside the actions cell or when text is selected', async () => {
    const onRowClick = vi.fn()
    renderWithProviders(
      <DataTable
        rows={rows}
        onRowClick={onRowClick}
        columns={[
          { field: 'name', headerName: '姓名', width: 120 },
          {
            field: 'actions',
            headerName: '操作',
            width: 80,
            renderCell: () => <button type="button">编辑</button>,
          },
        ]}
      />,
    )

    await userEvent.click(screen.getByRole('button', { name: '编辑' }))
    expect(onRowClick).not.toHaveBeenCalled()

    const selSpy = vi.spyOn(window, 'getSelection').mockReturnValue({ toString: () => '张三' } as Selection)
    await userEvent.click(screen.getByText('张三'))
    expect(onRowClick).not.toHaveBeenCalled()

    selSpy.mockReturnValue({ toString: () => '' } as Selection)
    await userEvent.click(screen.getByText('张三'))
    expect(onRowClick).toHaveBeenCalledTimes(1)
    expect(onRowClick.mock.calls[0][0]).toMatchObject({ row: rows[0], id: 1 })
    selSpy.mockRestore()
  })

  it('shows a custom empty-state overlay when there are no rows', () => {
    renderWithProviders(<DataTable rows={[]} columns={columns} />)
    expect(screen.getByTestId('empty-rows-overlay')).toBeInTheDocument()
    expect(screen.getByText('无记录')).toBeInTheDocument()
  })

  it('keeps the rows on screen while the next page loads', async () => {
    const { rerender } = renderWithProviders(
      <DataTable rows={rows} columns={columns} rowCount={40} paginationMode="server" paginationModel={{ page: 0, pageSize: 20 }} />,
    )
    rerender(
      <DataTable rows={rows} columns={columns} rowCount={40} paginationMode="server" paginationModel={{ page: 0, pageSize: 20 }} loading />,
    )
    await waitFor(() => expect(screen.getByRole('cell', { name: '张三' })).toBeInTheDocument())
    expect(within(screen.getByRole('table')).getByText('张三')).toBeInTheDocument()
  })

  it('lets a header align differently from its cells', () => {
    renderWithProviders(
      <DataTable
        rows={[{ id: 1, total: 1200 }]}
        columns={[{ field: 'total', headerName: '合计', width: 120, type: 'number', align: 'right', headerAlign: 'center' }]}
      />,
    )

    expect(screen.getByRole('columnheader', { name: '合计' }).style.textAlign).toBe('center')
    expect(screen.getByRole('cell', { name: '1200' }).style.textAlign).toBe('right')
  })
})
