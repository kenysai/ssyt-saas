import { useCallback, useEffect, useRef } from 'react'
import { Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, Typography, useMediaQuery, useTheme } from '@mui/material'
import { Check as CheckIcon, Replay as ClearIcon } from '@mui/icons-material'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { hasInk } from '../offerUtils'

// The server refuses a signature picture larger than 2000 x 1000 pixels, so the drawing buffer stays inside it:
// the pad is at most 1000 CSS pixels wide, drawn at up to twice that.
const MAX_CSS_WIDTH = 1000
const MAX_SCALE = 2
const MIN_CSS_HEIGHT = 150
const HEIGHT_RATIO = 0.28
const STROKE = '#1e293b'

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
  const theme = useTheme()
  const fullScreen = useMediaQuery(theme.breakpoints.down('sm'))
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
    <Dialog open onClose={busy ? undefined : onCancel} fullScreen={fullScreen} maxWidth="md" fullWidth aria-labelledby="signature-pad-title">
      <DialogTitle id="signature-pad-title">{t('recruit.label.offerLink.signTitle')}</DialogTitle>
      <DialogContent>
        <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>{t('recruit.label.offerLink.signHint')}</Typography>
        <Box sx={{ border: 2, borderStyle: 'dashed', borderColor: 'divider', borderRadius: 2, overflow: 'hidden', bgcolor: 'action.hover', lineHeight: 0 }}>
          <canvas
            ref={canvasRefCallback}
            aria-label={t('recruit.label.offerLink.signArea')}
            style={{ touchAction: 'none', cursor: 'crosshair', display: 'block', maxWidth: '100%' }}
            onPointerDown={start}
            onPointerMove={move}
            onPointerUp={stop}
            onPointerCancel={stop}
            onPointerLeave={stop}
          />
        </Box>
      </DialogContent>
      <DialogActions sx={{ px: 3, pb: 2, gap: 1, flexWrap: 'wrap', '& .MuiButton-root': { whiteSpace: 'nowrap', m: 0 } }}>
        <Button onClick={onCancel} disabled={busy}>{t('common.action.cancel')}</Button>
        <Button startIcon={<ClearIcon />} onClick={clear} disabled={busy}>{t('recruit.action.offerSignClear')}</Button>
        <Button variant="contained" color="success" startIcon={<CheckIcon />} onClick={save} disabled={busy}>{t('recruit.action.offerSignConfirm')}</Button>
      </DialogActions>
    </Dialog>
  )
}
