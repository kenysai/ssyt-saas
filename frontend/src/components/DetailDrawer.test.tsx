import { describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { DetailDrawer } from './DetailDrawer'
import { DetailField } from './DetailField'
import { DetailSection } from './DetailSection'

function setup(props: Partial<React.ComponentProps<typeof DetailDrawer>> = {}) {
  const onClose = vi.fn()
  renderWithProviders(
    <DetailDrawer open onClose={onClose} title="员工详情" {...props}>
      <p>正文内容</p>
    </DetailDrawer>,
  )
  return { onClose }
}

describe('DetailDrawer', () => {
  it('is a dialog named after its title, with the content inside', () => {
    setup()
    expect(screen.getByRole('dialog', { name: '员工详情' })).toHaveTextContent('正文内容')
  })

  it('renders nothing while closed', () => {
    setup({ open: false })
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('closes with the close button and with Escape', async () => {
    const { onClose } = setup()
    await userEvent.click(screen.getByRole('button', { name: '关闭' }))
    expect(onClose).toHaveBeenCalledTimes(1)
    await userEvent.keyboard('{Escape}')
    expect(onClose).toHaveBeenCalledTimes(2)
  })

  it('shows header actions and the pinned footer next to the content', () => {
    setup({ actions: <button>编辑</button>, footer: <button>保存</button> })
    expect(screen.getByRole('button', { name: '编辑' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '保存' })).toBeInTheDocument()
  })

  it('shows a spinner instead of the content while loading', () => {
    setup({ loading: true })
    expect(screen.getByRole('progressbar')).toBeInTheDocument()
    expect(screen.queryByText('正文内容')).not.toBeInTheDocument()
  })
})

describe('DetailSection and DetailField', () => {
  it('shows a titled group of label/value rows', () => {
    renderWithProviders(
      <DetailSection title="基本信息">
        <DetailField label="邮箱">a@b.com</DetailField>
      </DetailSection>,
    )
    expect(screen.getByRole('heading', { name: '基本信息' })).toBeInTheDocument()
    expect(screen.getByText('邮箱')).toBeInTheDocument()
    expect(screen.getByText('a@b.com')).toBeInTheDocument()
  })

  it.each([null, undefined, '', false])('shows a dash for the empty value %j', (value) => {
    renderWithProviders(<DetailField label="电话">{value}</DetailField>)
    expect(screen.getByText('—')).toBeInTheDocument()
  })

  it('keeps 0 as a value', () => {
    renderWithProviders(<DetailField label="数量">{0}</DetailField>)
    expect(screen.getByText('0')).toBeInTheDocument()
  })
})
