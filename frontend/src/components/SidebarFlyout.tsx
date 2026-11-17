import { useLayoutEffect, useState, type CSSProperties } from 'react'
import { createPortal } from 'react-dom'
import { Box } from '@/ui'

interface FlyoutItem {
  key: string
  label: string
  selected: boolean
}

interface SidebarFlyoutProps {
  anchorEl: HTMLElement | null
  title: string
  items: FlyoutItem[]
  background: string
  onSelect: (key: string) => void
  // The panel is hovered too, so moving the pointer from the menu entry onto it keeps it open.
  onEnter: () => void
  onLeave: () => void
}

// The sub-menu of an entry of the collapsed (icon rail) sidebar, shown beside the entry.
// It has to be portalled: the rail is the full-width sidebar clipped to 56px, so anything in its
// flow would be clipped away.
export function SidebarFlyout({ anchorEl, title, items, background, onSelect, onEnter, onLeave }: SidebarFlyoutProps) {
  const [position, setPosition] = useState<CSSProperties | null>(null)

  useLayoutEffect(() => {
    if (!anchorEl) {
      setPosition(null)
      return
    }
    const rect = anchorEl.getBoundingClientRect()
    // 8px below the entry's top edge, and 8px to the right of the rail: the gap is part of the hover area.
    setPosition({ position: 'fixed', top: rect.top, left: rect.right + 8, zIndex: 1300 })
  }, [anchorEl])

  if (!anchorEl || !position) return null

  return createPortal(
    <div style={position} onMouseEnter={onEnter} onMouseLeave={onLeave}>
      <Box
        sx={{
          minWidth: 176, p: 0.75, bgcolor: background, color: '#18181B', borderRadius: '12px',
          border: '1px solid rgba(24,24,27,0.08)', boxShadow: '0 12px 32px -6px rgba(24,24,27,0.18)',
        }}
      >
        <Box
          component="span"
          sx={{ display: 'block', px: 1.25, pt: 0.5, color: 'rgba(24,24,27,0.5)', fontSize: '0.625rem', lineHeight: 1.8, letterSpacing: '0.08em' }}
        >
          {title}
        </Box>
        {items.map((item) => (
          <Box
            key={item.key}
            component="button"
            type="button"
            aria-current={item.selected ? 'page' : undefined}
            onClick={() => onSelect(item.key)}
            sx={{
              display: 'block', width: '100%', border: 0, textAlign: 'left', cursor: 'pointer',
              borderRadius: '6px', py: 0.625, px: 1.25, mb: 0.25, fontSize: '0.8125rem', whiteSpace: 'nowrap',
              bgcolor: item.selected ? 'rgba(79,70,229,0.3)' : 'transparent',
              color: item.selected ? '#18181B' : 'rgba(24,24,27,0.65)',
              fontWeight: item.selected ? 500 : 400,
              '&:hover': { bgcolor: item.selected ? 'rgba(79,70,229,0.12)' : 'rgba(24,24,27,0.06)', color: '#18181B' },
            }}
          >
            {item.label}
          </Box>
        ))}
      </Box>
    </div>,
    document.body,
  )
}
