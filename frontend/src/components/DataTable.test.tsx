import { describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { DataGrid } from '@mui/x-data-grid'
import { renderWithProviders } from '@/test/render'
import { DataTable } from './DataTable'

describe('DataTable', () => {
  const columns = [
    { field: 'name', headerName: '姓名', width: 120 },
    { field: 'actions', headerName: '操作', width: 120 },
  ]
  const rows = [{ id: 1, name: '张三', actions: '操作项' }]

  it('pins the actions column to the right edge with sticky positioning and opaque backgrounds', () => {
    const { container } = renderWithProviders(<DataTable rows={rows} columns={columns} />)
    const header = container.querySelector('.MuiDataGrid-columnHeader[data-field="actions"]') as HTMLElement
    const cell = container.querySelector('.MuiDataGrid-cell[data-field="actions"]') as HTMLElement

    expect(header).toBeTruthy()
    expect(cell).toBeTruthy()

    const headerStyle = getComputedStyle(header)
    expect(headerStyle.position).toBe('sticky')
    expect(headerStyle.right).toBe('0px')
    // grey.50 (#FAFAFA -> rgb(250, 250, 250)) matches the header row and row hover background
    expect(headerStyle.backgroundColor).toBe('rgb(250, 250, 250)')

    const cellStyle = getComputedStyle(cell)
    expect(cellStyle.position).toBe('sticky')
    expect(cellStyle.right).toBe('0px')
    // background.paper (#FFFFFF -> rgb(255, 255, 255))
    expect(cellStyle.backgroundColor).toBe('rgb(255, 255, 255)')
  })

  it('disables virtualization by default so horizontal or vertical scroll never unmounts the sticky actions column', () => {
    const inner = (DataGrid as unknown as { type: { render: (...args: unknown[]) => unknown } }).type
    const spy = vi.spyOn(inner, 'render')
    renderWithProviders(<DataTable rows={rows} columns={columns} />)
    expect(spy).toHaveBeenCalledWith(
      expect.objectContaining({
        disableVirtualization: true,
        disableRowSelectionOnClick: true,
        disableRowSelectionExcludeModel: true,
      }),
      null,
    )
    spy.mockRestore()
  })

  it('offers 20, 50 and 100 rows a page in the built-in footer', async () => {
    renderWithProviders(<DataTable rows={rows} columns={columns} />)

    // jsdom measures the grid at zero width, which leaves the footer's select hidden from the accessibility tree
    await userEvent.click(screen.getByRole('combobox', { hidden: true }))
    const options = await screen.findAllByRole('option')
    expect(options.map((option) => Number(option.textContent))).toEqual([20, 50, 100])
  })

  it('uses the active language for the grid chrome and keeps the app no-records text', () => {
    renderWithProviders(<DataTable rows={[]} columns={columns} />)

    expect(screen.getByText('每页行数:')).toBeInTheDocument()
    expect(screen.queryByText(/Rows per page/)).not.toBeInTheDocument()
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
      expect.anything(),
    )
  })

  it('gives the column preceding actions flex: 1 when all other columns have fixed width so actions reaches the far right edge', () => {
    const inner = (DataGrid as unknown as { type: { render: (...args: unknown[]) => unknown } }).type
    const spy = vi.spyOn(inner, 'render')
    renderWithProviders(
      <DataTable
        rows={rows}
        columns={[
          { field: 'name', headerName: '姓名', width: 120 },
          { field: 'actions', headerName: '操作', width: 80 },
        ]}
      />,
    )
    expect(spy).toHaveBeenCalledWith(
      expect.objectContaining({
        columns: [
          { field: 'name', headerName: '姓名', flex: 1, minWidth: 120, width: undefined },
          { field: 'actions', headerName: '操作', width: 80, resizable: false },
        ],
      }),
      null,
    )
    spy.mockRestore()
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
    selSpy.mockRestore()
  })

  it('shows a custom empty-state overlay when there are no rows', () => {
    renderWithProviders(<DataTable rows={[]} columns={columns} />)
    expect(screen.getByTestId('empty-rows-overlay')).toBeInTheDocument()
    expect(screen.getByText('无记录')).toBeInTheDocument()
  })
})
