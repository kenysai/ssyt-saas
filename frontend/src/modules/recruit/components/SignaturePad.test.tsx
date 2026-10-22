import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { SignaturePad } from './SignaturePad'

// jsdom has no canvas: a stand-in that remembers what was drawn and answers getImageData with it.
function fakeContext() {
  let inked = false
  const ctx = {
    scale: vi.fn(), save: vi.fn(), restore: vi.fn(), setTransform: vi.fn(), beginPath: vi.fn(), moveTo: vi.fn(), stroke: vi.fn(),
    lineTo: vi.fn(() => { inked = true }),
    clearRect: vi.fn(() => { inked = false }),
    getImageData: vi.fn((_x: number, _y: number, w: number, h: number) => {
      const data = new Uint8ClampedArray(w * h * 4)
      if (inked) data[3] = 255
      return { data }
    }),
    strokeStyle: '', lineWidth: 0, lineCap: '', lineJoin: '',
  }
  return ctx
}

let ctx: ReturnType<typeof fakeContext>
beforeEach(() => {
  ctx = fakeContext()
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(ctx as unknown as CanvasRenderingContext2D)
  vi.spyOn(HTMLCanvasElement.prototype, 'toDataURL').mockReturnValue('data:image/png;base64,SIGNED')
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(600)
})
afterEach(() => vi.restoreAllMocks())

const show = (props: Partial<{ onSave: (s: string) => void; onCancel: () => void; busy: boolean }> = {}) => {
  const onSave = props.onSave ?? vi.fn()
  const onCancel = props.onCancel ?? vi.fn()
  renderWithProviders(<SignaturePad onSave={onSave} onCancel={onCancel} busy={props.busy} />)
  return { onSave, onCancel, canvas: screen.getByLabelText('签名区域') as HTMLCanvasElement }
}

const draw = (canvas: HTMLCanvasElement) => {
  fireEvent.pointerDown(canvas, { clientX: 10, clientY: 10, pointerId: 1 })
  fireEvent.pointerMove(canvas, { clientX: 40, clientY: 30, pointerId: 1 })
  fireEvent.pointerUp(canvas, { pointerId: 1 })
}

describe('SignaturePad', () => {
  it('refuses a blank pad, with the words asking for a signature, and hands nothing over', async () => {
    const { onSave } = show()
    await userEvent.click(screen.getByRole('button', { name: '确认签名并接受' }))
    expect(await screen.findByText('请先在签名区域手写您的签名')).toBeInTheDocument()
    expect(onSave).not.toHaveBeenCalled()
  })

  it('hands over the signature as a PNG data URL once something was drawn', async () => {
    const { onSave, canvas } = show()
    draw(canvas)
    expect(ctx.lineTo).toHaveBeenCalled()
    await userEvent.click(screen.getByRole('button', { name: '确认签名并接受' }))
    expect(onSave).toHaveBeenCalledWith('data:image/png;base64,SIGNED')
  })

  it('draws only while the pointer is down', () => {
    const { canvas } = show()
    fireEvent.pointerMove(canvas, { clientX: 40, clientY: 30, pointerId: 1 })
    expect(ctx.lineTo).not.toHaveBeenCalled()
  })

  it('is blank again after "clear and redo"', async () => {
    const { onSave, canvas } = show()
    draw(canvas)
    await userEvent.click(screen.getByRole('button', { name: '清除重写' }))
    await userEvent.click(screen.getByRole('button', { name: '确认签名并接受' }))
    expect(onSave).not.toHaveBeenCalled()
  })

  it('keeps the picture inside what the server takes: at most twice the size, never past 2000 x 1000', () => {
    vi.spyOn(window, 'devicePixelRatio', 'get').mockReturnValue(3)
    const { canvas } = show()
    expect(canvas.width).toBe(1200) // 600 css pixels at the cap of 2, not at 3
    expect(canvas.width).toBeLessThanOrEqual(2000)
    expect(canvas.height).toBeLessThanOrEqual(1000)
  })

  it('can be cancelled', async () => {
    const first = show()
    await userEvent.click(screen.getByRole('button', { name: '取消' }))
    expect(first.onCancel).toHaveBeenCalled()
  })

  it('has every button off while a signature is on its way', () => {
    show({ busy: true })
    for (const name of ['取消', '清除重写', '确认签名并接受']) expect(screen.getByRole('button', { name })).toBeDisabled()
  })
})
