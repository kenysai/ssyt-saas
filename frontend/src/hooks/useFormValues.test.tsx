import { describe, expect, it } from 'vitest'
import { useState } from 'react'
import { Form, Input } from 'antd'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useFormValues } from './useFormValues'

interface Values {
  name: string
  note: string
}

// A dialog reads its values outside the fields, and the form is not connected until its items have mounted: this is
// the shape of that moment — the hook is used while no Form is in the tree yet.
function ReadsBeforeTheFormIsThere() {
  const [form] = Form.useForm<Values>()
  const values = useFormValues(form, { name: '王治', note: '' })
  return <div data-testid="read">{`${values.name}|${values.note}`}</div>
}

// The other half: once the fields are there, what the form holds is what is read.
function ReadsWhatWasTyped() {
  const [form] = Form.useForm<Values>()
  const values = useFormValues(form, { name: '王治', note: '旧备注' })
  const [plain] = useState(true)
  return (
    <>
      <Form form={form} layout="vertical" initialValues={{ name: '王治', note: '旧备注' }}>
        <Form.Item name="name" label="姓名"><Input /></Form.Item>
      </Form>
      <div data-testid="read">{`${values.name}|${values.note}|${plain}`}</div>
    </>
  )
}

describe('the values a dialog reads out of its form', () => {
  it('has the shape the form was opened with, even before the fields have mounted', () => {
    renderWithProviders(<ReadsBeforeTheFormIsThere />)
    expect(screen.getByTestId('read')).toHaveTextContent('王治|')
  })

  it('follows what is typed, and keeps the fields that are not on screen', async () => {
    renderWithProviders(<ReadsWhatWasTyped />)
    await userEvent.type(screen.getByLabelText('姓名'), 'x')
    expect(await screen.findByText(/王治x\|旧备注\|true/)).toBeInTheDocument()
  })
})
