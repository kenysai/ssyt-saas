import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { useQuery } from '@tanstack/react-query'
import { Button, Cascader, Input } from 'antd'
import { districtApi, type District } from '@/modules/district/api'
import palette from '@/theme/palette'
import { Box, Text } from '@/ui'
import { CITY_NONE, CITY_OTHER, type CityValue, EMPTY_CITY } from './cityValue'

// Where somebody is based: a province and a city from the dictionary, or a city that is not in it, typed in as
// 其他（手填）. Only one of the two is ever stored, so the field holds one value with two sides: a district code, and
// the text of 其他 (which means something only while there is no code). A filter adds 「未填」beside them.
//
// The picker is one control: a Cascader that walks 省 → 市 (or stops at the province: a municipality, 香港/澳门),
// with 「其他（手填）」 and 「未填」 as its first two rows - and the text box 其他（手填） needs, which appears
// whenever there is no code (also before anything was picked, which is where a typed city goes).

interface CityFieldProps {
  value: CityValue
  onChange: (value: CityValue) => void
  // The name of the picker. The box 其他（手填）opens is named after it too (其他城市), so a screen reader - and a
  // test - can tell the two apart.
  label: string
  // What the empty box says. Where a form draws the name above the field, this stays the hint ("choose or type a
  // city"); in a filter panel, which shows no name of its own, the caller passes the name here instead.
  placeholder?: string
  // Offer 「未填」: a filter asks "nobody" as well as "somewhere".
  includeNone?: boolean
  // Offer 「其他（手填）」. Off for a field whose owner has nowhere to keep a typed city (a workplace's own address is
  // where its detail goes), so the box that would swallow the text is not drawn at all.
  allowOther?: boolean
  disabled?: boolean
}

interface CityOption {
  value: string
  label: string
  children?: CityOption[]
}

// The flat list the API answers with, as the two columns the picker walks. A province with no city under it (北京/
// 天津/上海/重庆, 香港/澳门) is a leaf: picking it is the whole answer.
/** What a district is called here: the English name in the English interface, the Chinese one otherwise (and
 *  whenever the English column is empty — a long name an autonomous prefecture reads better in its own language). */
function labelOf(d: District, english: boolean): string {
  return (english ? d.en_name : '') || d.name
}

function cityTree(districts: District[], english: boolean): CityOption[] {
  const cities = new Map<string, CityOption[]>()
  for (const d of districts) {
    if (d.level !== 2 || !d.parent_code) continue
    const under = cities.get(d.parent_code) ?? []
    under.push({ value: d.code, label: labelOf(d, english) })
    cities.set(d.parent_code, under)
  }
  const tree: CityOption[] = []
  for (const d of districts) {
    if (d.level !== 1) continue
    const under = cities.get(d.code)
    tree.push(under?.length ? { value: d.code, label: labelOf(d, english), children: under } : { value: d.code, label: labelOf(d, english) })
  }
  return tree
}

export function CityField({ value, onChange, label, placeholder, includeNone, allowOther = true, disabled }: CityFieldProps) {
  const { t, i18n } = useTranslation()
  const english = i18n.language.startsWith('en')
  // The dictionary is the same for every control on the page and changes once in a while, so it is fetched once and
  // shared through the cache.
  const { data, isError, refetch } = useQuery({ queryKey: ['districts'], queryFn: districtApi.list, staleTime: 30 * 60 * 1000 })
  // an empty list is a new array on every render, and the options are built from it
  const districts = useMemo(() => (data?.success ? data.data : []), [data])

  const options = useMemo<CityOption[]>(
    () => [
      ...(allowOther ? [{ value: CITY_OTHER, label: t('common.option.other') }] : []),
      ...(includeNone ? [{ value: CITY_NONE, label: t('common.option.noData') }] : []),
      ...cityTree(districts, english),
    ],
    [districts, includeNone, allowOther, english, t],
  )

  const provinces = useMemo(() => {
    const map = new Map<string, string>()
    for (const d of districts) if (d.parent_code) map.set(d.code, d.parent_code)
    return map
  }, [districts])

  // The picker walks the tree by code; 其他 and 未填 are paths of their own, and an empty field has no path at all.
  const path = useMemo(() => {
    const code = value.code
    if (code === CITY_NONE) return [CITY_NONE]
    if (code === CITY_OTHER) return [CITY_OTHER] // drawn as 其他（手填）, so the choice shows in the box
    if (!code) return []
    const province = provinces.get(code)
    return province ? [province, code] : [code]
  }, [value.code, provinces])

  const pick = (next: (string | number)[]) => {
    const chosen = String(next?.[next.length - 1] ?? '')
    if (!chosen) onChange(EMPTY_CITY) // cleared
    else if (chosen === CITY_OTHER) onChange({ code: CITY_OTHER, text: value.text }) // keep whatever was typed
    else if (chosen === CITY_NONE) onChange({ code: CITY_NONE, text: '' })
    else onChange({ code: chosen, text: '' }) // a district is the stronger answer: the typed text goes with it
  }

  const otherLabel = t('common.placeholder.cityOther')
  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5 }}>
      <Cascader
        options={options}
        value={path}
        onChange={pick}
        changeOnSelect
        showSearch
        allowClear
        // A failed load leaves only 其他（手填）, which reads as "there are no cities": the picker says why instead.
        disabled={disabled || isError}
        aria-label={label}
        placeholder={placeholder ?? t('common.placeholder.city')}
        style={{ width: '100%' }}
      />
      {allowOther && value.code === CITY_OTHER && (
        <Input
          aria-label={otherLabel}
          placeholder={otherLabel}
          disabled={disabled}
          maxLength={50}
          value={value.text}
          onChange={(event) => onChange({ code: CITY_OTHER, text: event.target.value })}
        />
      )}
      {isError && (
        <Text variant="caption" sx={{ display: 'block', mt: 0.5, color: palette.error.main }}>
          {t('common.city.loadFailed')}{' '}
          <Button type="link" size="small" style={{ padding: 0, height: 'auto' }} onClick={() => void refetch()}>
            {t('common.action.retry')}
          </Button>
        </Text>
      )}
    </Box>
  )
}
