import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, renderHook } from '@testing-library/react'
import { useRefitOnResize } from './useRefitOnResize'

// jsdom has no ResizeObserver: this one keeps the callbacks so a box change can be handed to the hook by hand.
class ObserverSpy {
  static made: ObserverSpy[] = []
  callback: ResizeObserverCallback
  boxes: Element[] = []
  disconnected = false
  constructor(callback: ResizeObserverCallback) {
    this.callback = callback
    ObserverSpy.made.push(this)
  }
  observe(box: Element) {
    this.boxes.push(box)
  }
  unobserve() {}
  disconnect() {
    this.disconnected = true
  }
  /** what the browser does when the box changes size */
  resize(width: number, height = 340) {
    act(() => this.callback([{ contentRect: { width, height } } as unknown as ResizeObserverEntry], this as unknown as ResizeObserver))
  }
}

const aPlot = (box = document.createElement('div')) => ({ container: box, chart: { forceFit: vi.fn() } })
const settled = () => act(() => vi.advanceTimersByTime(200))

beforeEach(() => {
  ObserverSpy.made = []
  vi.stubGlobal('ResizeObserver', ObserverSpy)
  vi.useFakeTimers()
})
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('useRefitOnResize', () => {
  it('re-fits the box the chart draws into once the box has settled', () => {
    const plot = aPlot()
    const { result } = renderHook(() => useRefitOnResize())
    act(() => result.current(plot as never))

    expect(ObserverSpy.made).toHaveLength(1)
    expect(ObserverSpy.made[0].boxes).toEqual([plot.container])

    ObserverSpy.made[0].resize(443)
    expect(plot.chart.forceFit).not.toHaveBeenCalled()
    settled()
    expect(plot.chart.forceFit).toHaveBeenCalledTimes(1)
  })

  it('redraws once for the whole drag, not once per frame of it', () => {
    const plot = aPlot()
    const { result } = renderHook(() => useRefitOnResize())
    act(() => result.current(plot as never))

    // a drag is a run of small moves: redrawing each of them is what the browser does through the stretched drawing,
    // and what the library draws asynchronously would land some frames twice and some not at all — seen as flicker
    for (const width of [1360, 1320, 1280, 1240, 1200]) {
      ObserverSpy.made[0].resize(width)
      act(() => vi.advanceTimersByTime(16))
    }
    expect(plot.chart.forceFit).not.toHaveBeenCalled()
    settled()
    expect(plot.chart.forceFit).toHaveBeenCalledTimes(1)
  })

  it('does not re-fit a box that has not changed, which would re-fit for ever', () => {
    const plot = aPlot()
    const { result } = renderHook(() => useRefitOnResize())
    act(() => result.current(plot as never))

    // the chart's own re-fit can report the same box again; a fit that never settles would loop
    ObserverSpy.made[0].resize(443)
    ObserverSpy.made[0].resize(443)
    ObserverSpy.made[0].resize(443.2)
    settled()
    expect(plot.chart.forceFit).toHaveBeenCalledTimes(1)
  })

  it('stops watching when the chart goes away, and does not draw after that', () => {
    const plot = aPlot()
    const { result, unmount } = renderHook(() => useRefitOnResize())
    act(() => result.current(plot as never))
    ObserverSpy.made[0].resize(443)
    unmount()
    expect(ObserverSpy.made[0].disconnected).toBe(true)
    settled()
    expect(plot.chart.forceFit).not.toHaveBeenCalled()
  })

  it('watches the new box when a chart is handed over again', () => {
    const first = aPlot()
    const second = aPlot()
    const { result } = renderHook(() => useRefitOnResize())
    act(() => result.current(first as never))
    act(() => result.current(second as never))

    // React hands the chart over again on a re-mount, so the box of the first one is left unwatched
    expect(ObserverSpy.made[0].disconnected).toBe(true)
    expect(ObserverSpy.made[1].boxes).toEqual([second.container])
    ObserverSpy.made[1].resize(322)
    settled()
    expect(first.chart.forceFit).not.toHaveBeenCalled()
    expect(second.chart.forceFit).toHaveBeenCalledTimes(1)
  })
})
