import { describe, expect, it } from 'vitest'
import { Form, Input } from 'antd'
import { screen } from '@testing-library/react'
import { renderWithProviders } from '@/test/render'

// The mark must not become part of the field's name: a text node inside the label would be read by a screen reader
// in the browser and matched by getByLabelText in the tests.
function RequiredField() {
  return (
    <Form layout="vertical">
      <Form.Item name="name" label="部门名称" rules={[{ required: true, message: '请输入部门名称' }]}>
        <Input />
      </Form.Item>
    </Form>
  )
}

describe('the required mark every form draws', () => {
  it('leaves the field named exactly as its label says', () => {
    renderWithProviders(<RequiredField />)
    expect(screen.getByLabelText('部门名称', { exact: true })).toBeInTheDocument()
  })

  it('is drawn, so nothing of it is read out', () => {
    renderWithProviders(<RequiredField />)
    const label = screen.getByText('部门名称')
    expect(label.querySelector('svg')).toBeInTheDocument()
    expect(label.textContent).toBe('部门名称')
  })
})
