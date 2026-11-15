import type { ReactNode } from 'react'
import type { FormConfig } from 'antd/es/config-provider/context'
import palette from './palette'

/**
 * What a required field's mark is, for every form in the app.
 *
 * antd draws its own as generated content on the label, and Chromium counts generated content as part of the label's
 * text — the field answers to `* 名称` in a real browser, which is neither what the label says nor what a screen
 * reader or an e2e query matches on. (jsdom never computes pseudo-elements, so the unit tests would not have caught
 * it.) The drawn mark keeps the name exactly the label, the same contract `Field` keeps for the pages that are not
 * forms — except that `Field` has to write the name out again for it, which a form item does not.
 */
export const formConfig: FormConfig = {
  requiredMark: (label: ReactNode, { required }: { required: boolean }) => (
    <>
      {label}
      {/* The mark is drawn, not typed. A "*" text node inside the label is part of the field's name: Chromium counts
          generated content (`::before`, which is how antd draws its own mark) and jsdom counts every text node in the
          label, so either way the field answers to something other than what the label says — `* 名称` in the browser,
          and `名称*` for `getByLabelText` in the tests. A path has no text, so the name stays exactly the label. */}
      {required && (
        <span aria-hidden style={{ color: palette.error.main, marginInlineStart: 4, display: 'inline-flex' }}>
          <svg viewBox="0 0 8 8" width="7" height="7" aria-hidden>
            <path d="M4 1v6M1.4 2.5l5.2 3M6.6 2.5l-5.2 3" stroke="currentColor" strokeWidth="1.2" strokeLinecap="round" fill="none" />
          </svg>
        </span>
      )}
    </>
  ),
}
