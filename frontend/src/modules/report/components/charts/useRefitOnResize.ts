import { useCallback, useEffect, useRef } from 'react'

const SETTLE_MS = 150

/** The class the chart's box wears, so `global.css` can stretch the last drawing to the box while it is resized. */
export const CHART_FITS_ITS_BOX = 'chart-fits-its-box'

/** The same, for a ring: it is drawn into a square box and has to stay square as it is stretched. */
export const CHART_FITS_ITS_BOX_SQUARE = 'chart-fits-its-box-square'

/**
 * A chart that is drawn at the size of its box, and follows that box as the window moves.
 *
 * The chart library does re-fit on window resize, but only 300ms after the resizing stops: G2's runtime debounces
 * the handler it binds (`debounce(() => this.forceFit(), 300)`) and that delay is not configurable. Until it fires a
 * chart keeps the width it was last drawn at, so while the window is dragged the bars and the ring hang out of a
 * card that has already narrowed, then snap back.
 *
 * The drawing is not remade on every frame of the drag either: the browser stretches the last drawing to the box
 * (`.chart-fits-its-box` in global.css), which is a composite, where a re-draw per frame flickers — the library's
 * drawing is asynchronous, so some frames are drawn twice and some not at all. The chart is redrawn once the box has
 * stopped changing, and that is where it becomes sharp again. This watches the box, so it also covers the changes a
 * window resize never raises: the sidebar folding, a longer translation.
 *
 * The library's own delayed re-fit still runs, on the same size, and changes nothing.
 */
export function useRefitOnResize() {
  const observer = useRef<ResizeObserver | null>(null)
  const settled = useRef<ReturnType<typeof setTimeout> | null>(null)

  const onReady = useCallback((plot: { container: HTMLElement; chart: { forceFit(): unknown } }) => {
    // the box the chart draws into, not the canvas inside it: the canvas is remade by the re-fit
    const box = plot.container
    let drawn = { width: box.clientWidth, height: box.clientHeight }
    if (settled.current) clearTimeout(settled.current)
    observer.current?.disconnect()
    observer.current = new ResizeObserver(([entry]) => {
      const width = Math.round(entry.contentRect.width)
      const height = Math.round(entry.contentRect.height)
      // the stretch of the drawing does not change the box, so this only guards a re-fit that reports nothing new
      if (width === drawn.width && height === drawn.height) return
      drawn = { width, height }
      if (settled.current) clearTimeout(settled.current)
      settled.current = setTimeout(() => {
        settled.current = null
        void plot.chart.forceFit()
      }, SETTLE_MS)
    })
    observer.current.observe(box)
  }, [])

  useEffect(
    () => () => {
      observer.current?.disconnect()
      if (settled.current) clearTimeout(settled.current)
    },
    [],
  )

  return onReady
}
