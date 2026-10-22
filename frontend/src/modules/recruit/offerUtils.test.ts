import { describe, expect, it } from 'vitest'
import i18n from 'i18next'
import type { Company } from '@/modules/company/api'
import type { Workplace } from '@/modules/workplace/api'
import type { Offer } from './api'
import {
  applyWorkplace, beijingDate, beijingDatePlus, buildOfferLinkText, buildOfferText, chineseDate, companiesDefaultFirst, dayText, emptyOfferForm,
  formToInput, hasInk, offerLetterData, offerToForm, presetDateTo, salaryCheck, spacedChineseDate,
} from './offerUtils'

const t = i18n.getFixedT('zh')

const offer = (extra: Partial<Offer> = {}): Offer => ({
  id: 1, candidate_id: 2, status: '已发出', company_id: 3, company_name: '演示科技', company_snapshot: null, workplace_id: null, workplace_name: null,
  position: '后端工程师', base: '', contract_years: 3, onboard_time: '', work_hours: '', salary_text: '', salary_value: 18000, salary_structure: '',
  probation_months: 3, probation_salary_rate: 80, social_insurance_note: '', benefits: '', onboard_date: '2026-11-16', work_location: '', notes: null,
  rejection_reason: null, rejection_note: null, candidate_note: null, candidate_decided_at: null, has_signature: false, signature_data: null,
  link_expires_at: null, link_locked: false, created_by_user_id: 'u', created_by_name: 'HR', created_at: '2026-10-21T17:30:00Z', updated_at: '2026-10-21T17:30:00Z',
  ...extra,
})

describe('a new offer form', () => {
  it('starts with the three numbers and nothing a company would own', () => {
    const f = emptyOfferForm('后端工程师')
    expect(f).toMatchObject({ position: '后端工程师', contractYears: '3', probationMonths: '3', probationSalaryRate: '80', companyId: '', workplaceId: '' })
    for (const k of ['base', 'salaryStructure', 'onboardTime', 'workHours', 'workLocation', 'socialInsuranceNote', 'benefits', 'notes', 'onboardDate', 'salaryValue'] as const) {
      expect(f[k], k).toBe('')
    }
  })

  it('is sent with numbers as numbers, texts trimmed, and an empty amount or date as null', () => {
    const f = { ...emptyOfferForm(' 工程师 '), companyId: '3', workplaceId: '9', salaryValue: '18000', onboardDate: '2026-11-16', benefits: ' x ' }
    expect(formToInput(f)).toMatchObject({
      company_id: 3, workplace_id: 9, position: '工程师', salary_value: 18000, onboard_date: '2026-11-16', benefits: 'x', contract_years: 3, probation_salary_rate: 80,
    })
    expect(formToInput({ ...f, salaryValue: '', onboardDate: '', workplaceId: '' })).toMatchObject({ salary_value: null, onboard_date: null, workplace_id: null })
  })

  it('puts a blank or broken number back to its default instead of sending NaN', () => {
    expect(formToInput({ ...emptyOfferForm(''), contractYears: '', probationMonths: 'abc', probationSalaryRate: ' ' })).toMatchObject({
      contract_years: 3, probation_months: 3, probation_salary_rate: 80,
    })
  })

  it('is filled from a saved offer, with null as empty', () => {
    expect(offerToForm(offer({ workplace_id: 7, salary_value: null, onboard_date: '2026-11-16T00:00:00Z' }))).toMatchObject({
      companyId: '3', workplaceId: '7', salaryValue: '', onboardDate: '2026-11-16',
    })
  })
})

describe('salaryCheck', () => {
  it.each([['', 'missing'], ['0', 'missing'], ['-5', 'missing'], ['abc', 'missing'], ['4999', 'low'], ['5000', 'ok'], ['20000', 'ok'], ['20001', 'high']])('%s is %s', (text, kind) => {
    expect(salaryCheck(text)).toBe(kind)
  })
})

describe('applyWorkplace', () => {
  const w = (extra: Partial<Workplace>) => ({ id: 5, name: '示例园区', address: '', offer_salary_structure: '', offer_social_insurance_note: '', ...extra }) as Workplace

  it('takes the name as the base and what the workplace has, and keeps what it has not', () => {
    const f = { ...emptyOfferForm('x'), workLocation: 'typed address', salaryStructure: 'typed structure', socialInsuranceNote: 'typed note' }
    expect(applyWorkplace(f, w({ address: '软件路 1 号' }))).toMatchObject({
      workplaceId: '5', base: '示例园区', workLocation: '软件路 1 号', salaryStructure: 'typed structure', socialInsuranceNote: 'typed note',
    })
    expect(applyWorkplace(f, w({ offer_salary_structure: 'A', offer_social_insurance_note: 'B' }))).toMatchObject({
      workLocation: 'typed address', salaryStructure: 'A', socialInsuranceNote: 'B',
    })
  })
})

it('lists the default company first, the others as they come', () => {
  const list = [{ id: 1, is_default: false }, { id: 2, is_default: true }, { id: 3, is_default: false }] as Company[]
  expect(companiesDefaultFirst(list).map((c) => c.id)).toEqual([2, 1, 3])
})

describe('the letter data of an offer', () => {
  const company = { display_name: '现在的名', hr_phone: '1', offer_payroll_bank: 'B', offer_internship_clause: 'I', offer_valid_days: 5, offer_documents: 'D' } as Company

  it('comes from the frozen snapshot once sent, whatever the company is now', () => {
    const snap = { company_id: 3, legal_name: 'L', display_name: '当时的名', hr_phone: '021', payroll_bank: '', internship_clause: '', valid_days: null, documents: '' }
    const d = offerLetterData(offer({ company_snapshot: snap }), '张三', company)
    expect(d).toMatchObject({ company_name: '当时的名', company_hr_phone: '021', company_payroll_bank: '', company_valid_days: null, candidate_name: '张三' })
  })

  it('comes from the company as it is for a draft', () => {
    const d = offerLetterData(offer({ status: '草稿' }), '张三', company)
    expect(d).toMatchObject({ company_name: '现在的名', company_payroll_bank: 'B', company_internship_clause: 'I', company_valid_days: 5, company_documents: 'D' })
  })

  it('dates the letter by the Beijing day it was written, and shows a signature only when accepted', () => {
    expect(offerLetterData(offer(), 'x').offer_date).toBe('2026年10月22日') // 17:30Z is already the 22nd in Beijing
    expect(offerLetterData(offer({ signature_data: 'data:image/png;base64,AA' }), 'x').signature_data).toBeNull()
    expect(offerLetterData(offer({ status: '已接受', signature_data: 'data:image/png;base64,AA' }), 'x').signature_data).toBe('data:image/png;base64,AA')
  })
})

describe('the texts HR copies', () => {
  it('writes the link message with the company, how long the offer stands only when it is said, and one of seven closings', () => {
    const first = buildOfferLinkText(t, '张三', '演示科技', 'https://x/public/offer/abc', 3, 0)
    expect(first).toBe('张三 您好！恭喜您通过演示科技的面试，请点击以下链接查看录用通知书并完成确认（offer3日内有效）：\n\nhttps://x/public/offer/abc\n\n期待您的加入，如有任何疑问请随时联系 HR！')
    const last = buildOfferLinkText(t, '张三', '', 'L', null, 0.999)
    expect(last).toBe('张三 您好！恭喜您通过我们的面试，请点击以下链接查看录用通知书并完成确认：\n\nL\n\n期待与您共事，如有任何问题请随时与我们联系，祝好！')
  })

  it('lists only what the offer has filled in, with the salary from the amount when there is no salary text', () => {
    const text = buildOfferText(t, offer({ work_location: '软件路 1 号', social_insurance_note: '' }), '张三')
    expect(text.split('\n')).toEqual([
      '张三您好，很高兴通知您通过面试，我们offer如下：', '',
      '聘用岗位：后端工程师', '月薪：18,000 元/月', '试用期3个月，试用期薪资按80%发放', '入职时间：2026-11-16', '报道地址：软件路 1 号',
    ])
  })
})

describe('dates', () => {
  it('reads the Beijing day, not the UTC one', () => {
    expect(beijingDate(new Date('2026-10-21T15:59:59Z'))).toBe('2026-10-21')
    expect(beijingDate(new Date('2026-10-21T16:00:00Z'))).toBe('2026-10-22')
  })

  it('counts days on from the Beijing day (the end of a month and of a year included)', () => {
    expect(beijingDatePlus(7, new Date('2026-10-21T16:30:00Z'))).toBe('2026-10-29')
    expect(presetDateTo(30, new Date('2026-12-15T00:00:00Z'))).toBe('2027-01-14')
  })

  it('writes the letter dates', () => {
    expect(chineseDate('2026-10-21')).toBe('2026年10月21日')
    expect(spacedChineseDate('2026-11-16')).toBe('2026 年 11 月 16 日')
    expect(spacedChineseDate(null)).toBe('—')
  })

  it('says how far a start day is', () => {
    expect(dayText(t, { days_until_onboard: null })).toBe('日期待确认')
    expect(dayText(t, { days_until_onboard: -3 })).toBe('已逾期 3 天')
    expect(dayText(t, { days_until_onboard: 0 })).toBe('今天入职')
    expect(dayText(t, { days_until_onboard: 12 })).toBe('距入职 12 天')
  })
})

describe('hasInk', () => {
  it('is true when any pixel is not transparent, false for a blank canvas', () => {
    expect(hasInk(new Uint8ClampedArray(16))).toBe(false)
    const px = new Uint8ClampedArray(16)
    px[11] = 255
    expect(hasInk(px)).toBe(true)
    px[11] = 0
    px[10] = 255 // colour without opacity is not ink
    expect(hasInk(px)).toBe(false)
  })
})
