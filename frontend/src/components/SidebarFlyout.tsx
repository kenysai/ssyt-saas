import { Box, ListItemButton, ListItemText, Paper, Popper, Typography } from '@mui/material'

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
export function SidebarFlyout({ anchorEl, title, items, background, onSelect, onEnter, onLeave }: SidebarFlyoutProps) {
  return (
    <Popper open={!!anchorEl} anchorEl={anchorEl} placement="right-start" sx={{ zIndex: (theme) => theme.zIndex.drawer + 1 }}>
      {/* the left padding is the gap to the rail, and part of the hover area */}
      <Box
        onMouseEnter={onEnter}
        onMouseLeave={onLeave}
        sx={{ pl: 1 }}
      >
        <Paper
          elevation={0}
          sx={{
            minWidth: 176, p: 0.75, bgcolor: background, color: '#fff', borderRadius: '10px',
            border: '1px solid rgba(255,255,255,0.1)', boxShadow: '0 12px 32px -6px rgba(0,0,0,0.4)',
          }}
        >
          <Typography
            variant="overline"
            sx={{ display: 'block', px: 1.25, pt: 0.5, color: 'rgba(255,255,255,0.4)', fontSize: '0.625rem', lineHeight: 1.8, letterSpacing: '0.08em' }}
          >
            {title}
          </Typography>
          {items.map((item) => (
            <ListItemButton
              key={item.key}
              selected={item.selected}
              onClick={() => onSelect(item.key)}
              sx={{
                borderRadius: '6px', py: 0.625, px: 1.25, mb: 0.25,
                color: item.selected ? '#fff' : 'rgba(255,255,255,0.65)',
                '&.Mui-selected': { bgcolor: 'rgba(79,70,229,0.3)', '&:hover': { bgcolor: 'rgba(79,70,229,0.35)' } },
                '&:hover': { bgcolor: 'rgba(255,255,255,0.08)', color: '#fff' },
              }}
            >
              <ListItemText primary={item.label} sx={{ '& .MuiListItemText-primary': { fontSize: '0.8125rem', fontWeight: item.selected ? 500 : 400, whiteSpace: 'nowrap' } }} />
            </ListItemButton>
          ))}
        </Paper>
      </Box>
    </Popper>
  )
}
