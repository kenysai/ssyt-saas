import { Box, Checkbox, FormControlLabel, FormGroup, Typography } from '@mui/material'
import { useTranslation } from 'react-i18next'

// The pseudo column that opens the sheet a record came from (the server keeps the same name).
export const ARCHIVE_SHEET_FIELD = '来源表'

interface ArchivePublicFieldsProps {
  headers: string[]
  value: string[]
  onChange: (fields: string[]) => void
  disabled?: boolean
}

// The columns of a batch that every recruiter sees when a new resume hits a record of it. None is ticked for a new
// batch: what is not opened here is seen only by who holds the permission to read the library.
export function ArchivePublicFields({ headers, value, onChange, disabled }: ArchivePublicFieldsProps) {
  const { t } = useTranslation()
  const toggle = (header: string) => onChange(value.includes(header) ? value.filter((h) => h !== header) : [...value, header])
  return (
    <Box role="group" aria-label={t('recruit.archiveLib.public.title')}>
      <Typography variant="subtitle2">{t('recruit.archiveLib.public.title')}</Typography>
      <Typography variant="caption" color="text.secondary" component="div" sx={{ mb: 0.5 }}>{t('recruit.archiveLib.public.hint')}</Typography>
      <FormGroup row>
        {[...headers.filter((h) => h !== ARCHIVE_SHEET_FIELD), ARCHIVE_SHEET_FIELD].map((h) => (
          <FormControlLabel
            key={h}
            sx={{ width: { xs: '50%', md: '33%' }, mr: 0 }}
            control={<Checkbox size="small" checked={value.includes(h)} disabled={disabled} onChange={() => toggle(h)} />}
            label={h === ARCHIVE_SHEET_FIELD ? t('recruit.archiveLib.public.sheet') : h}
          />
        ))}
      </FormGroup>
    </Box>
  )
}
