// How the charts lay themselves out, kept out of the chart components so a page can give the chart sharing its card
// row the same height without exporting a function from a file that is otherwise all components.
// (The app's lint keeps those files to components only, so that editing one leaves the other hot-reloadable.)

/** The pitch, and the thickness, of the rows of a stacked bar chart. */
export const STACKED_ROW_HEIGHT = 30

/** The height a stacked bar chart takes: one row per category, plus room for the axis and the legend. */
export const stackedBarHeight = (rows: number) => Math.max(260, rows * STACKED_ROW_HEIGHT + 70)

/**
 * The height every chart of the structure band draws itself. The four charts used to take their own heights — 340
 * for the row the stacked chart set, 260 for the row below it — and a ring, which is as tall as its card has room
 * for, then came out a different size in each row. One height for all four makes the cards end together and the
 * rings match: 340 is what the stacked chart needs for the 事业部 it shows (its top 8 plus 其他, one row each).
 */
export const CHART_HEIGHT = 9 * STACKED_ROW_HEIGHT + 70
