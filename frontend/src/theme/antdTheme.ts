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
    // The shape language, not the density: a 32px control at 10px radius reads soft while staying
    // as tight as the tables need. Panels, modals and cards go to 16, small chips to 8.
    borderRadius: 10,
    borderRadiusSM: 8,
    borderRadiusLG: 16,
    // The checkbox radius too: 6 on a 16px box is a circle, which reads as a radio.
    borderRadiusXS: 4,
    // The scrim the MUI theme used: a dark neutral at 45%, blurred by the modal/drawer mask config.
    colorBgMask: 'rgba(24, 24, 27, 0.45)',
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
      // No outline: the default button is a soft fill, not a 1px rectangle. The border is kept
      // transparent rather than removed so the box does not change size on hover or focus.
      defaultBorderColor: 'transparent',
      defaultColor: palette.text.primary,
      defaultBg: palette.grey[100],
      defaultHoverBg: palette.grey[200],
      defaultHoverBorderColor: 'transparent',
      defaultActiveBg: palette.grey[200],
      defaultActiveBorderColor: 'transparent',
    },
    Card: {
      borderRadiusLG: 16,
      headerFontSize: 14,
      headerFontSizeSM: 13,
      paddingLG: 16,
    },
    Table: {
      // The grey header strip is what made a list read as an admin grid; the header sits on the
      // same surface as the rows and is separated by weight, not by a band.
      headerBg: 'transparent',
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
      // The breadcrumb sits on the light top bar, over the page's own grey.
      itemColor: 'rgba(24,24,27,0.5)',
      linkColor: 'rgba(24,24,27,0.5)',
      linkHoverColor: '#18181B',
      lastItemColor: '#18181B',
      separatorColor: 'rgba(24,24,27,0.3)',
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
      borderRadiusLG: 16,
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
    Cascader: {
      // The department picker's panel: a column of the tree holds ten departments before it scrolls, as the picker
      // the app drew itself did. antd's 180 px shows five and a half of them.
      dropdownHeight: 320,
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
      // A pill, like a chip: the tag's own radius token, so it follows the theme rather than a CSS override.
      borderRadiusSM: 999,
    },
    Checkbox: {
      // Checkbox reads borderRadiusSM, which is 8 above: on a 16px box that is a circle, and a circle reads as a radio.
      borderRadiusSM: 4,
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
