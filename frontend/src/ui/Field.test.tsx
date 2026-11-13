import { describe, expect, it, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Input } from 'antd'
import { Field } from './Field'

describe('Field', () => {
  it('names its control through the label, so the field is found by what it is called', async () => {
    render(
      <Field label="姓名" required>
        <Input />
      </Field>,
    )
    const input = screen.getByLabelText('姓名')
    expect(input.tagName).toBe('INPUT')
    expect(input).toHaveAttribute('aria-required', 'true')
    // the asterisk is the label's decoration: the field's name is exactly the label
    expect(input).toHaveAttribute('aria-label', '姓名')
    await userEvent.type(input, '张三')
    expect(input).toHaveValue('张三')
  })

  it('points the control at its help line and marks it in error', () => {
    render(
      <Field label="入职日期" error helperText="不能晚于今天">
        <Input value="" onChange={() => {}} />
      </Field>,
    )
    const input = screen.getByLabelText('入职日期')
    const help = screen.getByText('不能晚于今天')
    expect(input).toHaveAttribute('aria-describedby', help.id)
    // antd draws the error state from the control's own status
    expect(input.closest('.ant-input-status-error')).not.toBeNull()
  })

  it('keeps an id and a label the caller already set', () => {
    render(
      <Field label="备注" helperText="">
        <Input id="custom-id" value="" onChange={() => {}} />
      </Field>,
    )
    expect(screen.getByLabelText('备注')).toHaveAttribute('id', 'custom-id')
    expect(screen.getByLabelText('备注')).not.toHaveAttribute('aria-describedby')
  })

  it('leaves a control without a label as it is', () => {
    const onChange = vi.fn()
    render(
      <Field>
        <Input aria-label="搜索" aria-describedby="hint" aria-required value="" onChange={onChange} />
      </Field>,
    )
    const input = screen.getByLabelText('搜索')
    expect(document.querySelector('label')).toBeNull()
    // the width box it is wrapped in says nothing, so it must not unsay what the control said itself
    expect(input).toHaveAttribute('aria-describedby', 'hint')
    expect(input).toHaveAttribute('aria-required', 'true')
  })

  it('adds the help line to what the control already describes itself with', () => {
    render(
      <Field label="候选人" helperText="可以打错字">
        <Input aria-describedby="count" value="" onChange={() => {}} />
      </Field>,
    )
    const input = screen.getByLabelText('候选人')
    expect(input.getAttribute('aria-describedby')).toBe(`count ${screen.getByText('可以打错字').id}`)
  })
})
