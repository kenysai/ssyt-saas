import { Autocomplete, TextField } from '@mui/material'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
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
    <Autocomplete
      multiple
      size="small"
      sx={{ minWidth: 240 }}
      options={options}
      getOptionLabel={(o) => o.name}
      isOptionEqualToValue={(a, b) => a.id === b.id}
      value={options.filter((o) => value.includes(o.id))}
      onChange={(_, selected) => onChange(selected.map((o) => o.id))}
      renderInput={(params) => <TextField {...params} label={t('recruit.filter.creator')} />}
      noOptionsText={t('recruit.message.noCreators')}
    />
  )
}
