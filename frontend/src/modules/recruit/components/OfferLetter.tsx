import { Fragment, type ReactNode } from 'react'
import i18n from 'i18next'
import { Box, Typography } from '@mui/material'
import type { OfferLetterData } from '../api'
import { spacedChineseDate } from '../offerUtils'

// The text of the letter is always Chinese (it is a document for the candidate), whichever language the screen is
// in, so it is read from the Chinese resources and not through the screen's own translator.
const raw = (k: string): string => {
  const v: unknown = i18n.getResource('zh', 'translation', `recruit.label.letter.${k}`)
  return typeof v === 'string' ? v : k
}
const zh = raw

// A sentence of the letter with its `{{name}}` marks filled: `bold` values are shown in bold, `plain` ones as they
// are. A value is put in as text, never read as markup.
function Words({ k, bold, plain }: { k: string; bold?: Record<string, string | number>; plain?: Record<string, string | number> }) {
  return (
    <>
      {raw(k).split(/(\{\{\w+\}\})/).map((part, i) => {
        const name = /^\{\{(\w+)\}\}$/.exec(part)?.[1]
        if (name === undefined) return <Fragment key={i}>{part}</Fragment>
        if (bold && name in bold) return <strong key={i}>{bold[name]}</strong>
        return <Fragment key={i}>{plain?.[name]}</Fragment>
      })}
    </>
  )
}

const lines = (text: string) => text.split(/\r?\n/).map((l) => l.trim()).filter(Boolean)

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <Box component="section" sx={{ mb: 2.5 }}>
      <Typography component="p" sx={{ fontWeight: 700, mb: 0.5 }}>{title}</Typography>
      {children}
    </Box>
  )
}

const listSx = { m: 0, pl: 2.5, '& li': { mb: 0.75 } }

// The formal offer letter, as the candidate reads it and HR previews and prints it. What is the company's own
// (the probation-period wording, the payroll bank, the documents to bring, how many days the offer stands, the
// phone of HR) comes only from the company's configuration: an empty one is left out of the letter, or reads
// "ask HR"; no company's own sentence is written here.
export function OfferLetter({ data }: { data: OfferLetterData }) {
  const company = data.company_name || zh('companyFallback')
  const salary = data.salary_value ? data.salary_value.toLocaleString('zh-CN') : '—'
  const documents = lines(data.company_documents ?? '')
  const bank = (data.company_payroll_bank ?? '').trim()
  const internship = (data.company_internship_clause ?? '').trim()
  const structure = (data.salary_structure ?? '').trim()
  const phone = (data.company_hr_phone ?? '').trim()
  const probation = data.probation_months ?? 3 // 0 is a value: no probation (only the contract years and the rate have a minimum of 1)

  const expiry: ReactNode[] = []
  if (data.company_valid_days) expiry.push(<Words key="days" k="s6Days" bold={{ days: data.company_valid_days }} />)
  expiry.push(zh('s6Date'), zh('s6Docs'), zh('s6Change'))

  return (
    <Box className="offer-letter" sx={{ fontFamily: '"Songti SC", "Noto Serif SC", "SimSun", serif', fontSize: 14, lineHeight: 1.9, color: 'text.primary' }}>
      <Typography component="h2" sx={{ fontSize: 20, fontWeight: 700, textAlign: 'center', mb: 3, letterSpacing: '0.3em' }}>{zh('title')}</Typography>

      <Typography component="p" sx={{ mb: 2 }}><Words k="greeting" bold={{ name: data.candidate_name || '—' }} /></Typography>
      <Typography component="p" sx={{ mb: 2.5 }}><Words k="intro" plain={{ company }} /></Typography>
      <Typography component="p" sx={{ fontWeight: 700, mb: 1.5 }}>{zh('heading')}</Typography>

      <Section title={zh('s1Title')}>
        <p><Words k="s1Body" bold={{ position: data.position || '—' }} /></p>
      </Section>

      <Section title={zh('s2Title')}>
        <Box component="ol" sx={listSx}>
          <li>
            {probation > 0
              ? <Words k="s2Contract" bold={{ years: data.contract_years || 3, months: probation }} />
              : <Words k="s2ContractNoProbation" bold={{ years: data.contract_years || 3 }} />}
          </li>
          {internship && <li>{internship}</li>}
          <li>{zh('s2Honest')}</li>
        </Box>
      </Section>

      <Section title={zh('s3Title')}>
        <Box component="ol" sx={listSx}>
          <li>
            {probation > 0
              ? <Words k="s3Salary" bold={{ salary, rate: data.probation_salary_rate || 80 }} />
              : <Words k="s3SalaryNoProbation" bold={{ salary }} />}
          </li>
          {structure && <li><Words k="s3Structure" bold={{ structure }} /></li>}
          <li>{zh('s3Tax')}<Box component="span" sx={{ color: 'error.main', fontWeight: 500 }}>{zh('s3Secret')}</Box></li>
          <li>{zh('s3Benefits')}</li>
        </Box>
      </Section>

      <Section title={zh('s4Title')}>
        <p>{zh('s4Docs')}</p>
        <Box sx={{ pl: 2, mb: 1, '& p': { m: 0 } }}>
          {documents.length === 0 && !bank && <p>{zh('askHr')}</p>}
          {documents.map((d, i) => <p key={i}>{`${String.fromCharCode(97 + i)}. ${d}`}</p>)}
          {bank && <p>{String.fromCharCode(97 + documents.length)}. <Words k="s4Bank" plain={{ bank }} /></p>}
        </Box>
        <p>
          <Words k="s4Time" bold={{ date: spacedChineseDate(data.onboard_date) }} />
          {data.onboard_time && <span>{'　'}<Words k="s4TimeSlot" bold={{ time: data.onboard_time }} /></span>}
        </p>
      </Section>

      <Section title={zh('s5Title')}>
        <p>{data.work_location || zh('askHr')}</p>
      </Section>

      <Section title={zh('s6Title')}>
        <p style={{ marginBottom: 8 }}>{zh('s6Intro')}</p>
        <Box component="ol" sx={listSx}>
          {expiry.map((item, i) => <li key={i}>{item}</li>)}
        </Box>
        <p style={{ marginTop: 8 }}><Words k="s6Note" plain={{ n: expiry.length }} /></p>
        <p style={{ marginTop: 8 }}>
          <Words k={phone ? 's6ContactPhone' : 's6Contact'} bold={{ dept: zh('s6Dept'), phone }} />
        </p>
        <p style={{ marginTop: 8 }}>{zh('s6Close')}</p>
      </Section>

      <Box sx={{ display: 'flex', alignItems: 'flex-end', justifyContent: 'space-between', mt: 4 }}>
        {data.signature_data ? (
          <Box sx={{ textAlign: 'center' }}>
            <Box component="img" src={data.signature_data} alt={zh('signatureAlt')} sx={{ height: 64, maxWidth: 200, objectFit: 'contain' }} />
            <Typography variant="caption" color="text.secondary" component="p">{zh('signatureCaption')}</Typography>
          </Box>
        ) : <span />}
        <Box sx={{ textAlign: 'right' }}>
          <Typography component="p" sx={{ fontWeight: 700 }}>{company}</Typography>
          <Typography component="p">{data.offer_date || ''}</Typography>
        </Box>
      </Box>
    </Box>
  )
}
