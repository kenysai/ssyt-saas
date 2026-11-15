import type { ReactNode } from 'react'
import type { FormConfig } from 'antd/es/config-provider/context'
import palette from './palette'

/**
 * What a required field's mark is, for every form in the app.
 *
 * antd draws it as generated content (`::before { content: "*" }` on the label), and Chromium counts generated
 * content as part of the label's text: the field answers to `* 名称` in a real browser, which is not what the label
 * says and not what a screen reader or an e2e query matches on. (jsdom never computes pseudo-elements, so the unit
 * tests would not have caught it either.) Drawing the mark as an aria-hidden span keeps the name exactly the label,
 * the same contract `Field` keeps for the pages that do not use a form.
 */
export const formConfig: FormConfig = {
  requiredMark: (label: ReactNode, { required }: { required: boolean }) => (
    <>
      {label}
      {required && <span aria-hidden style={{ color: palette.error.main, marginInlineStart: 4 }}>*</span>}
    </>
  ),
}
