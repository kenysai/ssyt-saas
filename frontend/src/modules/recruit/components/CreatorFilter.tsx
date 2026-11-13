import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { FilterSelect } from '@/components/antd/FilterControls'
import { Field } from '@/ui'
import { candidateApi, type CreatorOption } from '../api'
import { listOf } from '../utils'

interface CreatorFilterProps {
  value: string[]
  onChange: (ids: string[]) => void
}

// "Entered by": pick the HR users whose candidates to show. Offers the users whose candidates the viewer may see.
export function CreatorFilter({ value, onChange }: CreatorFilterProps) {
  const { t } = useTranslation()
  const { data } = useQuery({ queryKey: ['candidates', 'creator-options'], queryFn: candidateApi.creatorOptions })
  const options = listOf<CreatorOption>(data)
  return (
    <Field sx={{ minWidth: 170 }}>
      <FilterSelect
        label={t('recruit.filter.creator')}
        mode="multiple"
        value={value}
        onChange={(ids: string[]) => onChange(ids)}
        options={options.map((o) => ({ value: o.id, label: o.name }))}
        notFoundContent={t('recruit.message.noCreators')}
      />
    </Field>
  )
}
