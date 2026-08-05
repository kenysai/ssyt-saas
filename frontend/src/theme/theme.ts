import { createTheme } from '@mui/material/styles'
import type {} from '@mui/x-data-grid/themeAugmentation'
import palette from './palette'

const theme = createTheme({
  palette,
  typography: {
    fontFamily: '"Plus Jakarta Sans", "Helvetica", "Arial", sans-serif',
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
    borderRadius: 10,
  },
  // Compact spacing
  spacing: 8,  // Base spacing unit
  components: {
    MuiButton: {
      defaultProps: {
        disableElevation: true,
      },
      styleOverrides: {
        root: {
          textTransform: 'none',
          fontWeight: 500,
          fontSize: '0.8125rem',
          padding: '6px 12px',
          borderRadius: '8px',
        },
        sizeSmall: {
          padding: '4px 10px',
          fontSize: '0.75rem',
          borderRadius: '6px',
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
          boxShadow: '0 1px 2px 0 rgba(16,24,40,0.04), 0 4px 12px -2px rgba(16,24,40,0.05)',
          borderRadius: '16px',
          border: '1px solid #E0E0EA',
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
        rounded: {
          borderRadius: '12px',
        },
      },
    },
    MuiDataGrid: {
      styleOverrides: {
        root: {
          border: '1px solid #E0E0EA',
          borderRadius: '12px',
          backgroundColor: '#FFFFFF',
          '& .MuiDataGrid-columnHeaderRow': {
            backgroundColor: '#F0F0F5',
          },
          '& .MuiDataGrid-columnHeader': {
            fontSize: '0.75rem',
            fontWeight: 600,
            color: '#6E6E73',
            '&:focus, &:focus-within': { outline: 'none' },
          },
          '& .MuiDataGrid-filler': {
            backgroundColor: '#F0F0F5',
            borderBottom: '1px solid #E0E0EA',
          },
          '& .MuiDataGrid-scrollbarFiller': {
            backgroundColor: '#F0F0F5',
          },
          '& .MuiDataGrid-cell': {
            borderBottom: '1px solid #EBEBF0',
            '&:focus, &:focus-within': { outline: 'none' },
          },
          '& .MuiDataGrid-row': {
            minHeight: '44px !important',
            '&:hover': { backgroundColor: '#F8F8FC' },
            '&.Mui-selected': {
              backgroundColor: '#EDE9FE',
              '&:hover': { backgroundColor: '#DDD6FE' },
            },
          },
          '& .MuiDataGrid-footerContainer': {
            borderTop: '1px solid #E0E0EA',
            backgroundColor: '#F0F0F5',
            borderRadius: '0 0 12px 12px',
          },
        },
      },
    },
  },
})

export default theme
