import type { ReactNode } from 'react'
import { Result } from 'antd'
import { Text } from '@/ui'

/**
 * What a page shows in place of its content when there is nothing to show: a link that is expired, invalid or was
 * answered already, a written exam already handed in. The four public pages each drew their own — three sizes of
 * icon, two paddings, one of them a heading and the other two not.
 *
 * The mark is antd's Result. The title is our own heading: antd draws it as a plain div, and on a page that is
 * nothing but this notice, the title is what someone navigating by headings needs to find.
 */
export function NoticeScreen({ status, title, text, extra }: {
  status: 'error' | 'warning' | 'info' | 'success'
  title: string
  text?: ReactNode
  extra?: ReactNode
}) {
  return (
    <Result
      status={status}
      title={<Text variant="h6" component="h2" sx={{ fontWeight: 600 }}>{title}</Text>}
      subTitle={text}
      extra={extra}
    />
  )
}
