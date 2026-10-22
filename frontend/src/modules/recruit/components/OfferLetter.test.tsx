import { describe, expect, it } from 'vitest'
import { render, screen, within } from '@testing-library/react'
import type { OfferLetterData } from '../api'
import { OfferLetter } from './OfferLetter'

const base: OfferLetterData = {
  company_name: '演示科技', company_hr_phone: '', company_payroll_bank: '', company_internship_clause: '', company_valid_days: null, company_documents: '',
  candidate_name: '张三', position: '后端工程师', contract_years: 3, probation_months: 3, probation_salary_rate: 80, salary_value: 18000, salary_text: '',
  salary_structure: '', social_insurance_note: '', benefits: '', onboard_date: '2026-11-16', onboard_time: '', work_location: '', work_hours: '',
  offer_date: '2026年10月21日', status: '已发出', candidate_decided_at: null, signature_data: null,
}
const show = (extra: Partial<OfferLetterData> = {}) => render(<OfferLetter data={{ ...base, ...extra }} />)
const text = () => document.body.textContent ?? ''

describe('OfferLetter with a company that has configured nothing', () => {
  it('writes the universal clauses and none of a company\'s own', () => {
    show()
    expect(screen.getByRole('heading', { name: '录 用 通 知 书' })).toBeInTheDocument()
    expect(text()).toContain('尊敬的 张三 先生/女士，您好！')
    expect(text()).toContain('税前工资为人民币 18,000 元/月，试用期间薪资按 80% 核发。')
    // nothing the company has not said: no probation wording, structure, bank, validity, phone, address
    for (const gone of ['见习', '工资结构为', '储蓄卡', '日内收到确认', '电话为', '江苏', '无锡', '博到', '软件园']) expect(text(), gone).not.toContain(gone)
    // what is not given reads "ask HR", for the documents and the address
    expect(screen.getAllByText('请咨询 HR')).toHaveLength(2)
  })

  it('follows the stored probation: 0 months writes no probation sentence, 6 months writes 6', () => {
    show({ probation_months: 0 })
    expect(text()).toContain('您的劳动合同期限为 3 年。')
    expect(text()).toContain('税前工资为人民币 18,000 元/月。')
    for (const gone of ['为该合同期内的试用期', '试用期间薪资', '个月']) expect(text(), gone).not.toContain(gone)
  })

  it('writes the stored probation months, not the default', () => {
    show({ probation_months: 6 })
    expect(text()).toContain('自您向我司报到之日起 6 个月为该合同期内的试用期。')
  })

  it('numbers the lapse conditions without the days one, and points to the right one of them', () => {
    show()
    const section = screen.getByText('六、Offer 失效条件').closest('section')!
    expect(within(section).getAllByRole('listitem')).toHaveLength(3)
    expect(text()).toContain('如果失效是由于第 3 条情形造成的')
  })

  it('shows "—" for what is missing and the company as "本公司"', () => {
    show({ company_name: '', salary_value: null, position: '', onboard_date: null, candidate_name: '' })
    expect(text()).toContain('已经顺利通过本公司（以下简称：公司）')
    expect(text()).toContain('人民币 — 元/月')
    expect(text()).toContain('报到时间：—')
    expect(text()).toContain('您的岗位暂定为：—')
  })
})

describe('OfferLetter with the company\'s own clauses', () => {
  const own = {
    company_internship_clause: '报到前 5 天为见习期。', company_payroll_bank: '示例银行', company_valid_days: 3, company_documents: '居民身份证\n\n 毕业证 \n体检报告',
    company_hr_phone: '021-5555-0100', salary_structure: '基本工资60%+绩效40%', work_location: '软件路 1 号', onboard_time: '9:00-9:30',
  }

  it('writes each of them where it belongs', () => {
    show(own)
    expect(text()).toContain('报到前 5 天为见习期。')
    expect(text()).toContain('工资结构为基本工资60%+绩效40%。')
    expect(text()).toContain('我们未在此 Offer 发出后 3 日内收到确认入职的回复。')
    expect(text()).toContain('请在工作日联络我司人力资源部，电话为 021-5555-0100，以获取必要的协助。')
    expect(text()).toContain('软件路 1 号')
    expect(text()).toContain('9:00-9:30，或以双方约定为准')
    expect(screen.queryByText('请咨询 HR')).not.toBeInTheDocument()
  })

  it('lists the documents one to a line, the bank card last, and counts the lapse conditions again', () => {
    show(own)
    expect(text()).toContain('a. 居民身份证')
    expect(text()).toContain('b. 毕业证')
    expect(text()).toContain('c. 体检报告')
    expect(text()).toContain('d. 示例银行储蓄卡')
    expect(text()).toContain('如果失效是由于第 4 条情形造成的')
  })

  it('asks HR for the documents only when neither the documents nor the bank is given', () => {
    show({ company_payroll_bank: '示例银行' })
    expect(text()).toContain('a. 示例银行储蓄卡')
    expect(screen.getAllByText('请咨询 HR')).toHaveLength(1) // only the address
  })

  it('puts a company\'s text in as text, never as markup', () => {
    show({ company_internship_clause: '<img src=x onerror=alert(1)>', candidate_name: '<b>x</b>' })
    expect(document.querySelector('img')).toBeNull()
    expect(text()).toContain('<img src=x onerror=alert(1)>')
    expect(text()).toContain('<b>x</b>')
  })
})

describe('OfferLetter signature', () => {
  it('shows the candidate\'s signature when there is one, and the company and date at the foot', () => {
    show({ signature_data: 'data:image/png;base64,AAAA', status: '已接受' })
    expect(screen.getByRole('img', { name: '候选人签名' })).toHaveAttribute('src', 'data:image/png;base64,AAAA')
    expect(text()).toContain('2026年10月21日')
  })

  it('has no signature picture otherwise', () => {
    show()
    expect(screen.queryByRole('img')).not.toBeInTheDocument()
  })
})
