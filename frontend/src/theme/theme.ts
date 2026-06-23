import { createTheme } from '@mui/material/styles'
import palette from './palette'

const theme = createTheme({
  palette,
  typography: {
    fontFamily: '"Inter", "Roboto", "Helvetica", "Arial", sans-serif',
    // All font sizes reduced for compact, Cloudflare-like appearance
    h1: {
      fontSize: '1.5rem',    // 24px (was 2.5rem/40px)
      fontWeight: 600,
      lineHeight: 1.3,
    },
    h2: {
      fontSize: '1.25rem',   // 20px (was 2rem/32px)
      fontWeight: 600,
      lineHeight: 1.35,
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
    borderRadius: 6,  // Slightly smaller radius
  },
  // Compact spacing
  spacing: 8,  // Base spacing unit
  components: {
    MuiButton: {
      styleOverrides: {
        root: {
          textTransform: 'none',
          fontWeight: 500,
          fontSize: '0.8125rem',  // 13px
          padding: '6px 12px',    // More compact
        },
        sizeSmall: {
          padding: '4px 10px',
          fontSize: '0.75rem',   // 12px
        },
        sizeMedium: {
          padding: '6px 14px',
        },
        sizeLarge: {
          padding: '8px 16px',
          fontSize: '0.875rem',  // 14px
        },
      },
    },
    MuiCard: {
      styleOverrides: {
        root: {
          boxShadow: 'none',
          borderRadius: '8px',
          border: '1px solid #E2E8F0',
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
            backgroundColor: 'rgba(37, 99, 235, 0.12)',
            '&:hover': {
              backgroundColor: 'rgba(37, 99, 235, 0.18)',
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
              borderColor: palette.primary.main,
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
        },
      },
    },
    MuiChip: {
      styleOverrides: {
        root: {
          fontSize: '0.75rem',    // 12px
          height: 24,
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
          fontSize: '0.75rem',    // 12px for headers
          fontWeight: 600,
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
          height: 40,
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
          height: 48,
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
        },
      },
    },
    MuiTypography: {
      styleOverrides: {
        root: {
          fontSize: '0.8125rem',
        },
      },
    },
    MuiTab: {
      styleOverrides: {
        root: {
          fontSize: '0.8125rem',
          minHeight: 40,
          padding: '8px 16px',
        },
      },
    },
    MuiTabs: {
      styleOverrides: {
        root: {
          minHeight: 40,
        },
      },
    },
    MuiDialog: {
      styleOverrides: {
        paper: {
          borderRadius: 8,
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
      styleOverrides: {
        root: {
          fontSize: '0.8125rem',
          padding: '8px 12px',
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
      },
    },
  },
})

export default theme
