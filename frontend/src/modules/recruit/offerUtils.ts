import i18n from 'i18next'
import type { TFunction } from 'i18next'
import type { Company } from '@/modules/company/api'
import type { Workplace } from '@/modules/workplace/api'
import {
  OFFER_REASON_KEYS, OFFER_STATUS_KEYS,
  type Offer, type OfferInput, type OfferLetterData, type OfferStatus, type OnboardingItem, type OnboardingRisk,
} from './api'

// ---------------------------------------------------------------- the words an offer is written and sent in

// The letter and the message that carries its link are for the candidate, in Chinese whichever language the
// screen is in; the English locale only holds a reference translation of them.
export const fixedZh = (): TFunction => i18n.getFixedT('zh')

export const offerStatusLabel = (t: TFunction, status: OfferStatus | string) => {
  const key = OFFER_STATUS_KEYS[status as OfferStatus]
  return key ? t(`recruit.status.${key}`) : status
}

// A refusal reason is shown translated when it is one of the fixed words, and as it is otherwise.
export const offerReasonLabel = (t: TFunction, reason: string) => {
  const key = OFFER_REASON_KEYS[reason]
  return key ? t(`recruit.label.${key}`) : reason
}

// ---------------------------------------------------------------- dates (the business day is the Beijing one)

const BEIJING = 'Asia/Shanghai'

// "2026-10-21": the calendar day it is in Beijing at that moment, whatever the viewer's own time zone is.
export function beijingDate(at: Date = new Date()): string {
  return new Intl.DateTimeFormat('en-CA', { timeZone: BEIJING, year: 'numeric', month: '2-digit', day: '2-digit' }).format(at)
}

// The Beijing day `days` after today, "2026-10-28".
export function beijingDatePlus(days: number, now: Date = new Date()): string {
  const [y, m, d] = beijingDate(now).split('-').map(Number)
  return new Date(Date.UTC(y, m - 1, d + days)).toISOString().slice(0, 10)
}

// "2026年10月21日": the date line of the letter.
export function chineseDate(isoDate: string): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(isoDate)
  return m ? `${m[1]}年${m[2]}月${m[3]}日` : ''
}

// "2026 年 10 月 21 日": the reporting date inside the letter ("—" when there is none).
export function spacedChineseDate(isoDate: string | null | undefined): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(isoDate ?? '')
  return m ? `${m[1]} 年 ${m[2]} 月 ${m[3]} 日` : '—'
}

// ---------------------------------------------------------------- the offer form

// The company-free defaults of a new offer: three numbers, nothing else. No company's address, hours, salary
// structure, social insurance or benefits is written for HR: a workplace brings its own when HR picks it.
export const OFFER_DEFAULTS = { contractYears: 3, probationMonths: 3, probationSalaryRate: 80 }
export const SALARY_LOW = 5000
export const SALARY_HIGH = 20000

// What the form holds while it is typed in: text, even for the numbers.
export interface OfferFormState {
  companyId: string
  workplaceId: string
  position: string
  base: string
  salaryValue: string
  salaryStructure: string
  contractYears: string
  probationMonths: string
  probationSalaryRate: string
  onboardTime: string
  workHours: string
  onboardDate: string
  workLocation: string
  socialInsuranceNote: string
  benefits: string
  notes: string
}

export const emptyOfferForm = (position: string): OfferFormState => ({
  companyId: '',
  workplaceId: '',
  position,
  base: '',
  salaryValue: '',
  salaryStructure: '',
  contractYears: String(OFFER_DEFAULTS.contractYears),
  probationMonths: String(OFFER_DEFAULTS.probationMonths),
  probationSalaryRate: String(OFFER_DEFAULTS.probationSalaryRate),
  onboardTime: '',
  workHours: '',
  onboardDate: '',
  workLocation: '',
  socialInsuranceNote: '',
  benefits: '',
  notes: '',
})

export const offerToForm = (o: Offer): OfferFormState => ({
  companyId: String(o.company_id),
  workplaceId: o.workplace_id == null ? '' : String(o.workplace_id),
  position: o.position ?? '',
  base: o.base ?? '',
  salaryValue: o.salary_value == null ? '' : String(o.salary_value),
  salaryStructure: o.salary_structure ?? '',
  contractYears: String(o.contract_years ?? OFFER_DEFAULTS.contractYears),
  probationMonths: String(o.probation_months ?? OFFER_DEFAULTS.probationMonths),
  probationSalaryRate: String(o.probation_salary_rate ?? OFFER_DEFAULTS.probationSalaryRate),
  onboardTime: o.onboard_time ?? '',
  workHours: o.work_hours ?? '',
  onboardDate: (o.onboard_date ?? '').slice(0, 10),
  workLocation: o.work_location ?? '',
  socialInsuranceNote: o.social_insurance_note ?? '',
  benefits: o.benefits ?? '',
  notes: o.notes ?? '',
})

// A number the form holds as text, or the default when it is blank or not a number (the form never sends NaN).
const numberOr = (text: string, fallback: number) => {
  const n = Number(text)
  return text.trim() !== '' && Number.isFinite(n) ? n : fallback
}

export function formToInput(f: OfferFormState): OfferInput {
  const salary = f.salaryValue.trim() === '' ? null : Number(f.salaryValue)
  return {
    company_id: f.companyId ? Number(f.companyId) : undefined,
    workplace_id: f.workplaceId ? Number(f.workplaceId) : null,
    position: f.position.trim(),
    base: f.base.trim(),
    contract_years: numberOr(f.contractYears, OFFER_DEFAULTS.contractYears),
    onboard_time: f.onboardTime.trim(),
    work_hours: f.workHours.trim(),
    salary_value: salary != null && Number.isFinite(salary) ? salary : null,
    salary_structure: f.salaryStructure.trim(),
    probation_months: numberOr(f.probationMonths, OFFER_DEFAULTS.probationMonths),
    probation_salary_rate: numberOr(f.probationSalaryRate, OFFER_DEFAULTS.probationSalaryRate),
    social_insurance_note: f.socialInsuranceNote.trim(),
    benefits: f.benefits.trim(),
    onboard_date: f.onboardDate || null,
    work_location: f.workLocation.trim(),
    notes: f.notes.trim(),
  }
}

export type SalaryCheck = 'missing' | 'low' | 'high' | 'ok'

// "missing": nothing or not above zero (the form refuses); "low"/"high": outside 5000 to 20000 yuan, which asks for a second look.
export function salaryCheck(text: string): SalaryCheck {
  const n = Number(text)
  if (text.trim() === '' || !Number.isFinite(n) || n <= 0) return 'missing'
  if (n < SALARY_LOW) return 'low'
  if (n > SALARY_HIGH) return 'high'
  return 'ok'
}

// Picking a workplace: its name becomes the base, and what it brings (address, salary structure, social insurance
// note) replaces what is typed, but only when the workplace has one; the rest of the form stays as it is.
export function applyWorkplace(form: OfferFormState, w: Workplace): OfferFormState {
  return {
    ...form,
    workplaceId: String(w.id),
    base: w.name,
    workLocation: w.address || form.workLocation,
    salaryStructure: w.offer_salary_structure || form.salaryStructure,
    socialInsuranceNote: w.offer_social_insurance_note || form.socialInsuranceNote,
  }
}

// The companies to choose from: the default one first, then by name as the server lists them.
export function companiesDefaultFirst(companies: Company[]): Company[] {
  return [...companies].sort((a, b) => Number(b.is_default) - Number(a.is_default))
}

// ---------------------------------------------------------------- the letter

// The letter of an offer: from the company as it was when the offer was sent; a draft has no snapshot yet, so its
// preview takes the company as it is now (`company`).
export function offerLetterData(o: Offer, candidateName: string, company?: Company | null): OfferLetterData {
  const snap = o.company_snapshot
  return {
    company_name: snap ? snap.display_name : company?.display_name || o.company_name || '',
    company_hr_phone: snap ? snap.hr_phone : company?.hr_phone ?? '',
    company_payroll_bank: snap ? snap.payroll_bank : company?.offer_payroll_bank ?? '',
    company_internship_clause: snap ? snap.internship_clause : company?.offer_internship_clause ?? '',
    company_valid_days: snap ? snap.valid_days : company?.offer_valid_days ?? null,
    company_documents: snap ? snap.documents : company?.offer_documents ?? '',
    candidate_name: candidateName,
    position: o.position,
    contract_years: o.contract_years,
    probation_months: o.probation_months,
    probation_salary_rate: o.probation_salary_rate,
    salary_value: o.salary_value,
    salary_text: o.salary_text,
    salary_structure: o.salary_structure,
    social_insurance_note: o.social_insurance_note,
    benefits: o.benefits,
    onboard_date: o.onboard_date,
    onboard_time: o.onboard_time,
    work_location: o.work_location,
    work_hours: o.work_hours,
    offer_date: chineseDate(beijingDate(o.created_at ? new Date(o.created_at) : new Date())),
    status: o.status,
    candidate_decided_at: o.candidate_decided_at,
    signature_data: o.status === '已接受' ? o.signature_data : null,
  }
}

// What the form holds, as an offer not saved yet, for the preview before it is created.
export function formToPreviewOffer(f: OfferFormState, company: Company | null, now: Date = new Date()): Offer {
  const input = formToInput(f)
  return {
    id: 0, candidate_id: 0, status: '草稿',
    company_id: company?.id ?? 0, company_name: company?.display_name ?? '', company_snapshot: null,
    workplace_id: input.workplace_id ?? null, workplace_name: null,
    position: input.position ?? '', base: input.base ?? '',
    contract_years: input.contract_years ?? OFFER_DEFAULTS.contractYears,
    onboard_time: input.onboard_time ?? '', work_hours: input.work_hours ?? '',
    salary_text: '', salary_value: input.salary_value ?? null, salary_structure: input.salary_structure ?? '',
    probation_months: input.probation_months ?? OFFER_DEFAULTS.probationMonths,
    probation_salary_rate: input.probation_salary_rate ?? OFFER_DEFAULTS.probationSalaryRate,
    social_insurance_note: input.social_insurance_note ?? '', benefits: input.benefits ?? '',
    onboard_date: input.onboard_date ?? null, work_location: input.work_location ?? '', notes: null,
    rejection_reason: null, rejection_note: null, candidate_note: null, candidate_decided_at: null,
    has_signature: false, signature_data: null, link_expires_at: null, link_locked: false,
    created_by_user_id: '', created_by_name: null, created_at: now.toISOString(), updated_at: now.toISOString(),
  }
}

// ---------------------------------------------------------------- the texts HR copies

const CLOSING_COUNT = 7

// The whole line of the message that goes with the link: who it is to, which company, how long the offer stands
// (only when the company says), the link and a closing line (one of seven, picked by `pick`, a number below 1).
export function buildOfferLinkText(
  t: TFunction, candidateName: string, companyName: string, link: string, validDays: number | null, pick: number = Math.random(),
): string {
  const closing = t(`recruit.label.offerCopy.closing${Math.floor(pick * CLOSING_COUNT) + 1}`)
  const valid = validDays ? t('recruit.label.offerCopy.valid', { days: validDays }) : ''
  return t('recruit.label.offerCopy.link', { name: candidateName, company: companyName || t('recruit.label.offerCopy.us'), valid, link, closing })
}

// The offer in a few lines, to paste into a chat: only what has been filled in.
export function buildOfferText(t: TFunction, o: Offer, candidateName: string): string {
  const lines = [t('recruit.label.offerCopy.hello', { name: candidateName || '' }), '']
  const add = (key: string, value: string | number | null | undefined) => {
    if (value !== null && value !== undefined && value !== '') lines.push(t(`recruit.label.offerCopy.${key}`, { value }))
  }
  add('position', o.position)
  add('workHours', o.work_hours)
  add('salary', o.salary_text || (o.salary_value ? t('recruit.label.offerCopy.salaryPerMonth', { amount: o.salary_value.toLocaleString() }) : ''))
  add('salaryStructure', o.salary_structure)
  if (o.probation_months) lines.push(t('recruit.label.offerCopy.probation', { months: o.probation_months, rate: o.probation_salary_rate }))
  add('socialInsurance', o.social_insurance_note)
  add('benefits', o.benefits)
  add('onboardDate', o.onboard_date)
  add('location', o.work_location)
  return lines.join('\n')
}

export interface OfferEmailTemplate {
  subject: string
  body: string
}

// Builds a structured offer email (subject + body) with the candidate's online confirmation link and key offer details.
export function buildOfferEmailTemplate(
  o: Offer,
  candidateName: string,
  link: string,
  company?: Company | null,
): OfferEmailTemplate {
  const snap = o.company_snapshot
  const companyDisplay = snap?.display_name || company?.display_name || o.company_name || '本公司'
  const hrPhone = snap?.hr_phone || company?.hr_phone || ''
  const validDays = snap?.valid_days ?? company?.offer_valid_days ?? null
  const position = o.position || '录用岗位'
  const salary = o.salary_text || (o.salary_value ? `税前人民币 ${o.salary_value.toLocaleString('zh-CN')} 元/月` : '详见正式录用通知书')
  const onboardDate = o.onboard_date ? spacedChineseDate(o.onboard_date) : '待确认'
  const onboardTime = o.onboard_time ? ` ${o.onboard_time}` : ''
  const workLocation = o.work_location || '详见正式录用通知书'

  const subject = `【录用通知书】${companyDisplay} - 诚邀您加入（${candidateName} - ${position}）`
  const bodyLines = [
    `尊敬的 ${candidateName}：`,
    '',
    `您好！非常荣幸地通知您，您已顺利通过 ${companyDisplay} 的全部面试考核。我们十分认可您的专业能力与综合素养，现正式向您发出入职录用邀请（Offer）。`,
    '',
    '【录用核心信息摘要】',
    `• 录用公司：${companyDisplay}`,
    `• 聘用岗位：${position}`,
    `• 薪酬标准：${salary}`,
    `• 合同期限：${o.contract_years || 3} 年（试用期 ${o.probation_months ?? 3} 个月）`,
    `• 报到时间：${onboardDate}${onboardTime}`,
    `• 报到地点：${workLocation}`,
    '',
    '【在线查阅与签署确认（重要）】',
    '请点击下方专属安全链接，输入您本人手机号的【中间四位数字】完成身份核验后，在线阅读完整的《录用通知书》并手写电子签名确认是否接受 Offer：',
    link,
    validDays ? `（注：本录用通知书及在线确认链接自发出之日起 ${validDays} 日内有效，请您及时查阅并确认。）` : '（注：请您在收到本邮件后及时点击链接完成在线签署确认。）',
    '',
    hrPhone ? `如有任何疑问，欢迎随时与 HR 联系（联系电话：${hrPhone}）。` : '如有任何疑问，欢迎直接回复本邮件或与招聘负责人联系。',
    '',
    `期待您的加入，与 ${companyDisplay} 携手共创佳绩！`,
    '',
    `${companyDisplay} 人力资源部`,
    chineseDate(beijingDate()),
  ]

  return {
    subject,
    body: bodyLines.join('\n'),
  }
}

// Puts text on the clipboard: the clipboard API where there is one, else a hidden textarea. False when neither worked.
export async function copyText(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
      return true
    }
    const ta = document.createElement('textarea')
    ta.value = text
    ta.style.position = 'fixed'
    ta.style.opacity = '0'
    document.body.appendChild(ta)
    ta.select()
    const done = document.execCommand('copy')
    document.body.removeChild(ta)
    return done
  } catch {
    return false
  }
}

// ---------------------------------------------------------------- the pending-onboarding overview

export const ONBOARDING_RISKS: OnboardingRisk[] = ['overdue', 'within7', 'no-date', 'later']

export const RISK_COLORS: Record<OnboardingRisk, 'error' | 'warning' | 'secondary' | 'success'> = {
  overdue: 'error',
  within7: 'warning',
  'no-date': 'secondary',
  later: 'success',
}

// "N days to go / starts today / N days overdue / date to be confirmed".
export function dayText(t: TFunction, item: Pick<OnboardingItem, 'days_until_onboard'>): string {
  const d = item.days_until_onboard
  if (d == null) return t('recruit.label.onboarding.dayUnknown')
  if (d < 0) return t('recruit.label.onboarding.dayOverdue', { days: Math.abs(d) })
  if (d === 0) return t('recruit.label.onboarding.dayToday')
  return t('recruit.label.onboarding.dayLeft', { days: d })
}

// The quick date filters: due within 7 (the "soon" figure), 14 and 30 days.
export const ONBOARDING_PRESETS = [7, 14, 30] as const

// The last day a preset takes in: that many days after today in Beijing (not the UTC day an ISO string would give).
export const presetDateTo = (days: number, now: Date = new Date()) => beijingDatePlus(days, now)

// ---------------------------------------------------------------- the signature

// True when something was drawn: at least one pixel of the canvas (RGBA, four numbers each) is not transparent.
export function hasInk(pixels: ArrayLike<number>): boolean {
  for (let i = 3; i < pixels.length; i += 4) if (pixels[i] > 0) return true
  return false
}
