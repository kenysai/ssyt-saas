import type { ThemeConfig } from 'antd'
import palette from './palette'

// The antd tokens are derived from the same palette as the MUI theme, so a component
// that has been converted keeps the colours, radius and type scale the app already uses.
const FONT_FAMILY =
  '"Plus Jakarta Sans", -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Segoe UI", "Helvetica Neue", Arial, sans-serif'

const antdTheme: ThemeConfig = {
  token: {
    colorPrimary: palette.primary.main,
    colorSuccess: palette.success.main,
    colorWarning: palette.warning.main,
    colorError: palette.error.main,
    colorInfo: palette.info.main,
    colorText: palette.text.primary,
    colorTextSecondary: palette.text.secondary,
    colorTextTertiary: palette.grey[500],
    colorTextQuaternary: palette.text.disabled,
    colorBorder: palette.divider,
    colorBorderSecondary: palette.grey[100],
    colorBgLayout: palette.background.default,
    colorBgContainer: palette.background.paper,
    colorFillTertiary: palette.grey[100],
    fontFamily: FONT_FAMILY,
    fontSize: 13,
    borderRadius: 6,
    controlHeight: 32,
    controlHeightSM: 28,
  },
  components: {
    Button: {
      fontWeight: 500,
      defaultShadow: 'none',
      primaryShadow: 'none',
    },
    Table: {
      headerBg: palette.grey[50],
      headerColor: palette.text.secondary,
      headerSplitColor: 'transparent',
      rowHoverBg: palette.grey[50],
      borderColor: palette.grey[100],
      cellPaddingBlock: 10,
      cellPaddingInline: 12,
      cellFontSize: 13,
      headerBorderRadius: 0,
    },
    Select: {
      optionSelectedBg: palette.primary.light,
    },
    Tag: {
      defaultBg: palette.grey[100],
    },
    Segmented: {
      itemSelectedBg: palette.background.paper,
      trackBg: palette.grey[100],
    },
    Tooltip: {
      colorBgSpotlight: palette.grey[800],
    },
  },
}

export default antdTheme
