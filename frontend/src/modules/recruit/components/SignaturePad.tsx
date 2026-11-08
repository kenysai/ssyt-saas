import { useCallback, useEffect, useRef, useState } from 'react'
import { Button, Grid, Modal } from 'antd'
import { CheckOutlined, RedoOutlined } from '@ant-design/icons'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { Box, Text } from '@/ui'
import { hasInk } from '../offerUtils'

// The server refuses a signature picture larger than 2000 x 1000 pixels, so the drawing buffer stays inside it:
// the pad is at most 1000 CSS pixels wide, drawn at up to twice that.
const MAX_CSS_WIDTH = 1000
const MAX_SCALE = 2
const MIN_CSS_HEIGHT = 150
const HEIGHT_RATIO = 0.28
const STROKE = '#1e293b'

// The dashed frame the canvas sits in.
const PAD = { border: '2px dashed', borderColor: 'divider', borderRadius: 2, overflow: 'hidden', bgcolor: 'grey.100', lineHeight: 0 } as const

interface SignaturePadProps {
  onSave: (pngDataUrl: string) => void
  onCancel: () => void
  busy?: boolean
}

// A pad to sign on with a finger or a mouse: a canvas that takes pointer events, sharp on high-density screens,
// full screen on a phone. "Save" hands over the signature as a PNG data URL, and refuses a blank pad.
export function SignaturePad({ onSave, onCancel, busy }: SignaturePadProps) {
  const { t } = useTranslation()
  const toast = useToast()
  // On a phone the pad takes the whole screen, as the dialog did.
  const screens = Grid.useBreakpoint()
  const fullScreen = !screens.sm
  // The dialog zooms in: a stroke that began while it was still flying is lost, so the pad takes no pointer
  // events until it has landed.
  const [opened, setOpened] = useState(false)
  const canvasRef = useRef<HTMLCanvasElement | null>(null)
  const drawing = useRef(false)
  const last = useRef<{ x: number; y: number } | null>(null)
  const scale = useRef(1)

  // The buffer is sized to the box the canvas sits in (known once the dialog has rendered it) and drawn at the
  // screen's pixel density; a resize clears the pad, as it changes the buffer.
  const fit = useCallback((canvas: HTMLCanvasElement) => {
    const width = Math.min(canvas.parentElement?.clientWidth || MAX_CSS_WIDTH, MAX_CSS_WIDTH)
    const height = Math.max(MIN_CSS_HEIGHT, Math.floor(width * HEIGHT_RATIO))
    scale.current = Math.min(window.devicePixelRatio || 1, MAX_SCALE)
    canvas.width = Math.floor(width * scale.current)
    canvas.height = Math.floor(height * scale.current)
    canvas.style.width = `${width}px`
    canvas.style.height = `${height}px`
    const ctx = canvas.getContext('2d')
    if (ctx) {
      ctx.scale(scale.current, scale.current)
      ctx.strokeStyle = STROKE
      ctx.lineWidth = 2.5
      ctx.lineCap = 'round'
      ctx.lineJoin = 'round'
    }
  }, [])

  // a stable ref callback: a new one on every render would size the canvas again, and so wipe the signature
  const canvasRefCallback = useCallback((canvas: HTMLCanvasElement | null) => {
    canvasRef.current = canvas
    if (canvas) fit(canvas)
  }, [fit])

  useEffect(() => {
    const onResize = () => canvasRef.current && fit(canvasRef.current)
    window.addEventListener('resize', onResize)
    return () => window.removeEventListener('resize', onResize)
  }, [fit])

  const point = (e: React.PointerEvent<HTMLCanvasElement>) => {
    const rect = e.currentTarget.getBoundingClientRect()
    return { x: e.clientX - rect.left, y: e.clientY - rect.top }
  }

  const start = (e: React.PointerEvent<HTMLCanvasElement>) => {
    e.preventDefault()
    e.currentTarget.setPointerCapture?.(e.pointerId)
    drawing.current = true
    last.current = point(e)
  }

  const move = (e: React.PointerEvent<HTMLCanvasElement>) => {
    if (!drawing.current || !last.current) return
    e.preventDefault()
    const ctx = e.currentTarget.getContext('2d')
    if (!ctx) return
    const p = point(e)
    ctx.beginPath()
    ctx.moveTo(last.current.x, last.current.y)
    ctx.lineTo(p.x, p.y)
    ctx.stroke()
    last.current = p
  }

  const stop = () => {
    drawing.current = false
    last.current = null
  }

  const clear = () => {
    const canvas = canvasRef.current
    const ctx = canvas?.getContext('2d')
    if (!canvas || !ctx) return
    ctx.save()
    ctx.setTransform(1, 0, 0, 1, 0, 0)
    ctx.clearRect(0, 0, canvas.width, canvas.height)
    ctx.restore()
  }

  const save = () => {
    const canvas = canvasRef.current
    const ctx = canvas?.getContext('2d')
    if (!canvas || !ctx || !hasInk(ctx.getImageData(0, 0, canvas.width, canvas.height).data)) {
      toast.error(t('recruit.message.offerSignatureInvalid'))
      return
    }
    onSave(canvas.toDataURL('image/png'))
  }

  return (
    <Modal
      open
      title={t('recruit.label.offerLink.signTitle')}
      width={fullScreen ? '100%' : 640}
      style={fullScreen ? { top: 0, maxWidth: '100%', margin: 0, paddingBottom: 0 } : undefined}
      onCancel={busy ? undefined : onCancel}
      // a stray tap beside the pad must not throw a signature away
      maskClosable={false}
      afterOpenChange={setOpened}
      closable={!busy}
      footer={[
        <Button key="cancel" onClick={onCancel} disabled={busy}>{t('common.action.cancel')}</Button>,
        <Button key="clear" icon={<RedoOutlined aria-hidden />} onClick={clear} disabled={busy}>{t('recruit.action.offerSignClear')}</Button>,
        <Button key="save" type="primary" icon={<CheckOutlined aria-hidden />} onClick={save} disabled={busy}>{t('recruit.action.offerSignConfirm')}</Button>,
      ]}
    >
      <Text variant="body2" color="text.secondary" sx={{ mb: 2, display: 'block' }}>{t('recruit.label.offerLink.signHint')}</Text>
      <Box sx={PAD}>
        <canvas
          ref={canvasRefCallback}
          aria-label={t('recruit.label.offerLink.signArea')}
          style={{ touchAction: 'none', cursor: 'crosshair', display: 'block', maxWidth: '100%', pointerEvents: opened ? undefined : 'none' }}
          onPointerDown={start}
          onPointerMove={move}
          onPointerUp={stop}
          onPointerCancel={stop}
          onPointerLeave={stop}
        />
      </Box>
    </Modal>
  )
}
