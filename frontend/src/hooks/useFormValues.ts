import { Form, type FormInstance } from 'antd'

/**
 * The values a form holds right now, with the ones it was opened with underneath.
 *
 * `Form.useWatch([], form)` hands over what the fields have registered so far, and a form is not connected until its
 * items have mounted: inside a dialog those mount after the dialog's own effects have run (the browser mounts a
 * Modal's body a moment later), so the first read can come back as an **empty object** — not `undefined`, which is
 * why `?? initialValues` does not cover it — and a render that reads `values.something` then throws, taking the
 * page down with it. Merging the initial values under the watched ones gives every render the shape it expects, and
 * a field that is not on screen keeps the value the form was opened with.
 */
export function useFormValues<Values extends object>(form: FormInstance<Values>, initial: Values): Values {
  const watched = Form.useWatch([], form) as Partial<Values> | undefined
  return { ...initial, ...(watched ?? {}) }
}
