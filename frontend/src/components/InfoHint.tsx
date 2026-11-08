import type { ReactNode } from 'react'
import { InfoCircleOutlined } from '@ant-design/icons'
import { Tooltip } from 'antd'
import palette from '@/theme/palette'

// A quiet ⓘ beside a heading: the explanation lives in a tooltip instead of a permanent banner.
// The mark is hidden from assistive tech, as MUI's icon was: a label on it would otherwise be read
// into the heading's accessible name ("…邮件 提示").
export function InfoHint({ title }: { title: ReactNode }) {
  return (
    <Tooltip title={title}>
      <InfoCircleOutlined
        data-testid="info-hint"
        aria-hidden
        style={{ fontSize: 14, color: palette.text.secondary, marginLeft: 4, verticalAlign: 'middle', cursor: 'help' }}
      />
    </Tooltip>
  )
}
