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
    // antd's popups start at 1000, which puts them *under* the sidebar flyout (1300): a select or
    // dropdown opened inside it would be drawn behind the panel it belongs to. Above the flyout,
    // under the toast region (2000).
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
      cellPaddingBlock: 12, // the tall size; middle (the size every list table uses) is 12/8
      cellPaddingInline: 12,
      // size="middle" has its own padding tokens, which is why the 12px above did not reach the cells
      cellPaddingInlineMD: 12,
      cellFontSize: 13,
      headerBorderRadius: 0,
      footerBg: palette.background.paper,
      stickyScrollBarBg: palette.grey[300],
    },
    Breadcrumb: {
      // The breadcrumb is the only one in the app, and it sits on the #0F172A top bar. antd's
      // defaults (colorTextDescription) put the parent links at 3.69:1 there.
      itemColor: 'rgba(255,255,255,0.55)',
      linkColor: 'rgba(255,255,255,0.55)',
      linkHoverColor: '#FFFFFF',
      lastItemColor: '#FFFFFF',
      separatorColor: 'rgba(255,255,255,0.3)',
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
