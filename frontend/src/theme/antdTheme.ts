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
    fontSizeSM: 12,
    fontSizeLG: 14,
    fontSizeHeading1: 24,
    fontSizeHeading2: 20,
    fontSizeHeading3: 18,
    fontSizeHeading4: 16,
    fontSizeHeading5: 14,
    lineHeight: 1.5,
    borderRadius: 6,
    borderRadiusSM: 4,
    borderRadiusLG: 12,
    borderRadiusXS: 2,
    controlHeight: 32,
    controlHeightSM: 28,
    controlHeightLG: 40,
    // The product sets a 220/56 sidebar and 16px content panels; keep them as tokens
    // so a converted layout reads them from the theme instead of hard-coding numbers.
    colorLink: palette.primary.main,
    colorFillSecondary: palette.grey[100],
    colorFillQuaternary: palette.grey[50],
    boxShadow: '0 1px 2px rgba(24,24,27,0.04), 0 8px 24px -8px rgba(24,24,27,0.08)',
    boxShadowSecondary: '0 12px 32px -6px rgba(24,24,27,0.16), 0 2px 8px rgba(24,24,27,0.06)',
    // TODO(antd-migration): antd's popups start at 1000, which puts them *under* the MUI drawer
    // (1200) and dialog (1300) still in use — a modal opened from inside a drawer then cannot be
    // clicked. Raise them above MUI's layers but under the toast region (2000). Drop this back to
    // the antd default once the last MUI layer is gone.
    zIndexPopupBase: 1500,
  },
  components: {
    Button: {
      fontWeight: 500,
      defaultShadow: 'none',
      primaryShadow: 'none',
      defaultBorderColor: palette.grey[200],
      defaultColor: palette.text.primary,
    },
    Card: {
      borderRadiusLG: 12,
      headerFontSize: 14,
      headerFontSizeSM: 13,
      paddingLG: 16,
    },
    Table: {
      headerBg: palette.grey[50],
      headerColor: palette.text.secondary,
      headerSplitColor: 'transparent',
      rowHoverBg: palette.grey[50],
      rowSelectedBg: 'rgba(79,70,229,0.08)',
      rowSelectedHoverBg: 'rgba(79,70,229,0.12)',
      borderColor: palette.grey[100],
      cellPaddingBlock: 12, // 13px * 1.5 line-height + 2 * 12 → the 44px row the product uses
      cellPaddingInline: 12,
      cellFontSize: 13,
      headerBorderRadius: 0,
      footerBg: palette.background.paper,
      stickyScrollBarBg: palette.grey[300],
    },
    Layout: {
      headerBg: palette.background.paper,
      bodyBg: palette.background.default,
      siderBg: palette.background.paper,
    },
    Menu: {
      itemHeight: 36,
      itemBorderRadius: 6,
      itemSelectedBg: palette.primary.light,
      itemSelectedColor: palette.primary.main,
      itemHoverBg: palette.grey[100],
      iconSize: 16,
      collapsedIconSize: 18,
    },
    Modal: {
      titleFontSize: 15,
      headerBg: palette.background.paper,
      contentBg: palette.background.paper,
      borderRadiusLG: 12,
    },
    Drawer: {
      // ...and its drawer below the MUI dialog, so a dialog opened from inside a drawer stays on
      // top of it (above the MUI drawer, so an antd drawer does cover an MUI one).
      zIndexPopup: 1250,
      footerPaddingBlock: 12,
      footerPaddingInline: 16,
    },
    Tabs: {
      itemColor: palette.text.secondary,
      itemSelectedColor: palette.primary.main,
      inkBarColor: palette.primary.main,
      titleFontSize: 13,
      horizontalItemPadding: '8px 0',
    },
    Form: {
      labelFontSize: 13,
      itemMarginBottom: 16,
      verticalLabelPadding: '0 0 4px',
    },
    Descriptions: {
      labelBg: palette.grey[50],
      titleMarginBottom: 8,
    },
    Select: {
      optionSelectedBg: palette.primary.light,
      optionHeight: 30,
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
