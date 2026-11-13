import { Input, Select, type InputProps, type SelectProps } from 'antd'
import { SearchOutlined } from '@ant-design/icons'
import palette from '@/theme/palette'

// A filter names itself, and the name is required. `label` is the whole job: it is what the reader sees inside the
// control and what a screen reader reads. The pages used to repeat `aria-label` + `prefix` + `placeholder` at every
// call site, and the ones that forgot one of the three were the filters nobody could name.

/** A filter dropdown. The name sits inside the box, where a chosen value would otherwise hide it. */
export function FilterSelect({ label, ...rest }: { label: string } & SelectProps) {
  return <Select prefix={label} aria-label={label} {...rest} />
}

/** The search box of a filter row: the name is its placeholder, behind the same magnifier everywhere. */
export function FilterInput({ label, ...rest }: { label: string } & InputProps) {
  return (
    <Input
      aria-label={label}
      placeholder={label}
      prefix={<SearchOutlined aria-hidden style={{ color: palette.text.secondary }} />}
      {...rest}
    />
  )
}
