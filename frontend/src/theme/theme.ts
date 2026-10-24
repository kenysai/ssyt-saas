import { createTheme } from '@mui/material/styles'
import type {} from '@mui/x-data-grid/themeAugmentation'
import palette from './palette'

const BORDER = palette.grey[200]
const FOCUS_RING = '0 0 0 3px rgba(79, 70, 229, 0.18)'
const MENU_SHADOW = '0 12px 32px -6px rgba(24,24,27,0.16), 0 2px 8px rgba(24,24,27,0.06)'
const CARD_SHADOW = '0 1px 2px rgba(24,24,27,0.04), 0 8px 24px -8px rgba(24,24,27,0.08)'

const theme = createTheme({
  palette,
  typography: {
    fontFamily:
      '"Plus Jakarta Sans", -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Segoe UI", "Helvetica Neue", Arial, sans-serif',
    // All font sizes reduced for compact, Cloudflare-like appearance
    h1: {
      fontSize: '1.5rem',    // 24px (was 2.5rem/40px)
      fontWeight: 600,
      lineHeight: 1.3,
      letterSpacing: '-0.02em',
    },
    h2: {
      fontSize: '1.25rem',   // 20px (was 2rem/32px)
      fontWeight: 600,
      lineHeight: 1.35,
      letterSpacing: '-0.015em',
    },
    h3: {
      fontSize: '1.125rem',  // 18px (was 1.75rem/28px)
      fontWeight: 600,
      lineHeight: 1.4,
    },
    h4: {
      fontSize: '1rem',      // 16px (was 1.5rem/24px)
      fontWeight: 600,
      lineHeight: 1.4,
    },
    h5: {
      fontSize: '0.9375rem', // 15px (was 1.25rem/20px)
      fontWeight: 600,
      lineHeight: 1.4,
    },
    h6: {
      fontSize: '0.875rem',  // 14px (was 1rem/16px)
      fontWeight: 600,
      lineHeight: 1.5,
    },
    body1: {
      fontSize: '0.875rem',  // 14px (was 1rem/16px)
      lineHeight: 1.5,
    },
    body2: {
      fontSize: '0.8125rem', // 13px (was 0.875rem/14px)
      lineHeight: 1.5,
    },
    caption: {
      fontSize: '0.75rem',   // 12px
      lineHeight: 1.4,
    },
    button: {
      fontSize: '0.8125rem', // 13px
      fontWeight: 500,
    },
  },
  shape: {
    borderRadius: 10,
  },
  // Compact spacing
  spacing: 8,  // Base spacing unit
  components: {
    MuiButton: {
      defaultProps: {
        disableElevation: true,
      },
      variants: [
        {
          props: { variant: 'contained', color: 'primary' },
          style: {
            backgroundImage: 'linear-gradient(180deg, #6366F1 0%, #4F46E5 100%)',
            boxShadow: '0 1px 2px rgba(49,46,129,0.35), inset 0 1px 0 rgba(255,255,255,0.18)',
            '&:hover': {
              backgroundImage: 'linear-gradient(180deg, #5B5EF0 0%, #4338CA 100%)',
              boxShadow: '0 2px 6px rgba(49,46,129,0.35), inset 0 1px 0 rgba(255,255,255,0.18)',
            },
            '&.Mui-disabled': { backgroundImage: 'none' },
          },
        },
      ],
      styleOverrides: {
        root: {
          textTransform: 'none',
          fontWeight: 500,
          fontSize: '0.8125rem',
          padding: '6px 12px',
          borderRadius: '10px',
          transition: 'background-color 150ms, border-color 150ms, box-shadow 150ms',
          '&.Mui-focusVisible': { boxShadow: FOCUS_RING },
        },
        outlined: {
          borderColor: palette.grey[300],
          color: palette.text.primary,
          '&:hover': { borderColor: palette.grey[400], backgroundColor: palette.grey[100] },
        },
        text: {
          '&:hover': { backgroundColor: palette.grey[100] },
        },
        sizeSmall: {
          padding: '4px 10px',
          fontSize: '0.75rem',
          borderRadius: '8px',
        },
        sizeMedium: {
          padding: '6px 14px',
        },
        sizeLarge: {
          padding: '8px 16px',
          fontSize: '0.875rem',
        },
      },
    },
    MuiCard: {
      styleOverrides: {
        root: {
          boxShadow: CARD_SHADOW,
          borderRadius: '16px',
          border: `1px solid ${BORDER}`,
        },
      },
    },
    MuiCardHeader: {
      styleOverrides: {
        root: {
          padding: '12px 16px',
        },
        title: {
          fontSize: '0.9375rem',  // 15px
          fontWeight: 600,
        },
        subheader: {
          fontSize: '0.8125rem',  // 13px
        },
      },
    },
    MuiCardContent: {
      styleOverrides: {
        root: {
          padding: '16px',
          '&:last-child': {
            paddingBottom: '16px',
          },
        },
      },
    },
    MuiDrawer: {
      styleOverrides: {
        paper: {
          backgroundColor: '#FFFFFF',
        },
      },
    },
    MuiListItemButton: {
      styleOverrides: {
        root: {
          padding: '8px 16px',
          fontSize: '0.8125rem',  // 13px
          '&.Mui-selected': {
            backgroundColor: 'rgba(79, 70, 229, 0.10)',
            '&:hover': {
              backgroundColor: 'rgba(79, 70, 229, 0.14)',
            },
          },
        },
      },
    },
    MuiListItemIcon: {
      styleOverrides: {
        root: {
          minWidth: 36,
          '& .MuiSvgIcon-root': {
            fontSize: '1.125rem',  // 18px icons
          },
        },
      },
    },
    MuiListItemText: {
      styleOverrides: {
        primary: {
          fontSize: '0.8125rem',  // 13px
        },
        secondary: {
          fontSize: '0.75rem',    // 12px
        },
      },
    },
    MuiTextField: {
      styleOverrides: {
        root: {
          '& .MuiOutlinedInput-root': {
            fontSize: '0.8125rem',  // 13px
            '&:hover fieldset': {
              borderColor: palette.grey[400],
            },
          },
          '& .MuiInputLabel-root': {
            fontSize: '0.8125rem',  // 13px
          },
        },
      },
    },
    MuiOutlinedInput: {
      styleOverrides: {
        root: {
          fontSize: '0.8125rem',
          backgroundColor: palette.background.paper,
          borderRadius: 10,
          transition: 'box-shadow 150ms',
          '& fieldset': { borderColor: palette.grey[300], transition: 'border-color 150ms' },
          '&.Mui-focused': { boxShadow: FOCUS_RING },
          '&.Mui-focused fieldset': { borderWidth: 1, borderColor: palette.primary.main },
          '&.Mui-error.Mui-focused': { boxShadow: '0 0 0 3px rgba(239, 68, 68, 0.18)' },
          '& .MuiOutlinedInput-input': {
            padding: '8px 12px',
          },
        },
      },
    },
    MuiInputLabel: {
      styleOverrides: {
        root: {
          fontSize: '0.8125rem',
          // MUI centres a resting label in a 56px field; ours is about 35px (see MuiOutlinedInput), so it sat low
          '&.MuiInputLabel-outlined:not(.MuiInputLabel-shrink)': { transform: 'translate(14px, 8px) scale(1)' },
        },
        sizeSmall: {
          fontSize: '0.75rem',
        },
      },
    },
    MuiSelect: {
      styleOverrides: {
        root: {
          fontSize: '0.8125rem',
        },
      },
    },
    MuiMenuItem: {
      styleOverrides: {
        root: {
          fontSize: '0.8125rem',
          padding: '8px 12px',
          minHeight: '32px',
          borderRadius: 8,
          margin: '0 4px',
        },
      },
    },
    MuiMenu: {
      styleOverrides: {
        paper: {
          border: `1px solid ${BORDER}`,
          borderRadius: 12,
          boxShadow: MENU_SHADOW,
        },
        list: { padding: 4 },
      },
    },
    MuiPopover: {
      styleOverrides: {
        paper: {
          border: `1px solid ${BORDER}`,
          borderRadius: 12,
          boxShadow: MENU_SHADOW,
        },
      },
    },
    MuiChip: {
      styleOverrides: {
        root: {
          fontSize: '0.75rem',    // 12px
          height: 24,
          borderRadius: 8,
          fontWeight: 500,
        },
        sizeSmall: {
          height: 20,
          fontSize: '0.6875rem',  // 11px
        },
      },
    },
    MuiTable: {
      styleOverrides: {
        root: {
          fontSize: '0.8125rem',  // 13px
        },
      },
    },
    MuiTableCell: {
      styleOverrides: {
        root: {
          padding: '10px 12px',
          fontSize: '0.8125rem',
        },
        head: {
          padding: '10px 12px',
          fontSize: '0.6875rem',  // 11px uppercase headers
          fontWeight: 600,
          textTransform: 'uppercase',
          letterSpacing: '0.04em',
          color: palette.text.secondary,
          backgroundColor: palette.grey[50],
        },
        sizeSmall: {
          padding: '6px 10px',
          fontSize: '0.75rem',
        },
      },
    },
    MuiTableRow: {
      styleOverrides: {
        root: {
          height: 44,
        },
      },
    },
    MuiToolbar: {
      styleOverrides: {
        root: {
          minHeight: 48,
        },
        dense: {
          minHeight: 40,
        },
      },
    },
    MuiAppBar: {
      styleOverrides: {
        root: {
          height: 40,
        },
      },
    },
    MuiAvatar: {
      styleOverrides: {
        root: {
          width: 28,
          height: 28,
          fontSize: '0.75rem',
        },
      },
    },
    MuiTooltip: {
      styleOverrides: {
        tooltip: {
          fontSize: '0.75rem',
          padding: '6px 10px',
          backgroundColor: palette.grey[900],
          borderRadius: 6,
        },
      },
    },
    MuiTypography: {
      styleOverrides: {
        body1: { fontSize: '0.875rem' },
        body2: { fontSize: '0.8125rem' },
      },
    },
    MuiTab: {
      styleOverrides: {
        root: {
          fontSize: '0.8125rem',
          minHeight: 40,
          padding: '8px 16px',
          fontWeight: 500,
          '&.Mui-selected': { fontWeight: 600 },
        },
      },
    },
    MuiTabs: {
      styleOverrides: {
        root: {
          minHeight: 40,
        },
        indicator: {
          height: 3,
          borderRadius: '3px 3px 0 0',
        },
      },
    },
    MuiDialog: {
      styleOverrides: {
        paper: {
          borderRadius: 20,
          border: `1px solid ${BORDER}`,
          boxShadow: '0 24px 48px -12px rgba(24,24,27,0.25)',
        },
      },
    },
    MuiBackdrop: {
      styleOverrides: {
        root: {
          backgroundColor: 'rgba(24, 24, 27, 0.45)',
          backdropFilter: 'blur(4px)',
          '&.MuiBackdrop-invisible': { backgroundColor: 'transparent', backdropFilter: 'none' },
        },
      },
    },
    MuiDialogTitle: {
      styleOverrides: {
        root: {
          fontSize: '0.9375rem',
          fontWeight: 600,
          padding: '16px 20px',
        },
      },
    },
    MuiDialogContent: {
      styleOverrides: {
        root: {
          padding: '16px 20px',
          fontSize: '0.8125rem',
        },
      },
    },
    MuiDialogActions: {
      styleOverrides: {
        root: {
          padding: '12px 20px',
        },
      },
    },
    MuiAlert: {
      variants: [
        { props: { variant: 'standard', severity: 'success' }, style: { border: '1px solid rgba(16,185,129,0.25)' } },
        { props: { variant: 'standard', severity: 'error' }, style: { border: '1px solid rgba(239,68,68,0.25)' } },
        { props: { variant: 'standard', severity: 'warning' }, style: { border: '1px solid rgba(245,158,11,0.3)' } },
        { props: { variant: 'standard', severity: 'info' }, style: { border: '1px solid rgba(14,165,233,0.25)' } },
      ],
      styleOverrides: {
        root: {
          fontSize: '0.8125rem',
          padding: '8px 12px',
          borderRadius: 10,
        },
        icon: {
          fontSize: '1rem',
        },
      },
    },
    MuiPagination: {
      styleOverrides: {
        root: {
          fontSize: '0.8125rem',
        },
      },
    },
    MuiPaper: {
      styleOverrides: {
        root: {
          backgroundImage: 'none',
        },
        rounded: {
          borderRadius: '14px',
        },
      },
    },
    MuiDataGrid: {
      styleOverrides: {
        root: {
          border: `1px solid ${BORDER}`,
          borderRadius: '16px',
          backgroundColor: palette.background.paper,
          '--DataGrid-t-color-border-base': BORDER,
          '& .MuiDataGrid-columnHeaderRow': {
            backgroundColor: palette.grey[50],
          },
          '& .MuiDataGrid-columnHeader': {
            fontSize: '0.6875rem',
            fontWeight: 600,
            textTransform: 'uppercase',
            letterSpacing: '0.04em',
            color: palette.text.secondary,
            '&:focus, &:focus-within': { outline: 'none' },
          },
          '& .MuiDataGrid-columnSeparator': { display: 'none' },
          '& .MuiDataGrid-filler': {
            backgroundColor: palette.grey[50],
            borderBottom: `1px solid ${BORDER}`,
          },
          '& .MuiDataGrid-scrollbarFiller': {
            backgroundColor: palette.grey[50],
          },
          '& .MuiDataGrid-cell': {
            borderBottom: `1px solid ${palette.grey[100]}`,
            '&:focus, &:focus-within': { outline: 'none' },
          },
          '& .MuiDataGrid-row': {
            minHeight: '44px !important',
            transition: 'background-color 120ms',
            '&:hover': { backgroundColor: palette.grey[50] },
            '&.Mui-selected': {
              backgroundColor: 'rgba(79, 70, 229, 0.08)',
              '&:hover': { backgroundColor: 'rgba(79, 70, 229, 0.12)' },
            },
          },
          '& .MuiDataGrid-footerContainer': {
            borderTop: `1px solid ${BORDER}`,
            backgroundColor: palette.background.paper,
            borderRadius: '0 0 16px 16px',
          },
        },
      },
    },
  },
})

export default theme
