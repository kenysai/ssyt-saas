import { Tag } from 'antd'
import { HistoryIcon } from '@/ui/icons'
import { useTranslation } from 'react-i18next'
import type { ArchiveRecord } from '../api'
import { Box, Text } from '@/ui'
import palette from '@/theme/palette'

// The columns of the old resume sheets that identify a record; the interview result and comment are shown on their own.
const GRID_KEYS = ['日期', 'base地', '岗位', '项目组', 'HR', '供应商', '面试官', '面试日期', '期望薪资', '入职周期', '备注']

function resultTone(result: string): 'success' | 'error' | 'default' {
  if (/通过|录用|offer|入职/i.test(result)) return 'success'
  if (/淘汰|不通过|未约面|放弃|不合适|重复/.test(result)) return 'error'
  return 'default'
}

// Shown on their own (the result and the comment) or already in the header (the name).
const OWN_KEYS = ['面试结果', '面试评价', '姓名']

const show = (v: unknown) => (v === null || v === undefined ? '' : typeof v === 'object' ? JSON.stringify(v) : String(v))

const CARD = {
  p: 1.5,
  border: '1px solid',
  borderColor: 'divider',
  borderRadius: 1,
  bgcolor: 'background.paper',
} as const

// The history of a person the archive already knows: one card per row of the old sheets, the interview result and the
// interviewer's comment first, so HR can judge whether to take the person again.
// `wrap` is for the whole record (the library's record dialog): a long free-text column is shown in full, wrapped;
// the hint on a duplicate hit keeps one shortened line per column.
export function ArchiveHitCards({ records, wrap }: { records: ArchiveRecord[]; wrap?: boolean }) {
  const { t } = useTranslation()
  if (records.length === 0) return null
  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
      {records.map((rec, i) => {
        const d = rec.data ?? {}
        const result = show(d['面试结果'])
        const comment = show(d['面试评价'])
        // The columns of a record are whatever the imported sheet had. The usual ones come first, in their order; any other
        // column that is there (a hit carries only the columns its batch makes public) follows.
        const keys = [...GRID_KEYS, ...Object.keys(d).filter((k) => !GRID_KEYS.includes(k) && !OWN_KEYS.includes(k))].filter((k) => show(d[k]) !== '')
        return (
          <Box key={rec.id ?? i} sx={CARD} data-testid="archive-record">
            <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 1 }}>
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75 }}>
                <HistoryIcon style={{ color: palette.warning.main }} aria-hidden />
                <Text variant="body2" sx={{ fontWeight: 600 }}>{rec.name || show(d['姓名']) || t('recruit.intake.archive.record')}</Text>
                {rec.source_sheet && <Tag>{rec.source_sheet}</Tag>}
              </Box>
              {result && <Tag color={resultTone(result)}>{result}</Tag>}
            </Box>
            <Box sx={{ display: 'grid', gridTemplateColumns: '1fr 1fr', columnGap: 2, rowGap: 0.25 }}>
              {keys.map((k) => (
                <Text
                  key={k}
                  variant="caption"
                  title={show(d[k])}
                  sx={wrap
                    ? { whiteSpace: 'pre-wrap', wordBreak: 'break-word', minWidth: 0 }
                    : { whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis', minWidth: 0 }}
                >
                  <span style={{ color: '#71717A', marginRight: 4 }}>{k}</span>{show(d[k])}
                </Text>
              ))}
            </Box>
            {rec.hidden_field_count != null && rec.hidden_field_count > 0 && (
              <Text variant="caption" color="text.secondary" component="div" sx={{ mt: 0.75 }}>
                {t('recruit.archiveLib.hiddenNote', { count: rec.hidden_field_count })}
              </Text>
            )}
            {comment && (
              <Text
                variant="caption"
                component="div"
                sx={{ mt: 1, p: 1, bgcolor: 'warning.light', borderRadius: 1, whiteSpace: 'pre-wrap', wordBreak: 'break-word' }}
              >
                {comment}
              </Text>
            )}
          </Box>
        )
      })}
    </Box>
  )
}
