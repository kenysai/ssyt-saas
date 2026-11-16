import { describe, expect, it } from 'vitest'
import type { Job, PoolCandidate } from './api'
import {
  degreeOf, inferJobDirection, inferRequiredDegree, inferRequiredYears, matchTier, parseSalaryRange, passesSalary, passesYears, ruleMatch, ruleMatcher,
} from './poolMatch'

const job = (over: Partial<Job> = {}): Job => ({
  id: 1, title: '', department: '', project_team_id: 1, project_team_name: 'T', base_location: '', district_code: null, district_name: null,
  job_description: '', status: '招聘中', headcount: 1,
  salary_min: null, salary_max: null, candidate_count: 0, onboarded_count: 0, created_at: '', updated_at: '', ...over,
})
const person = (over: Partial<PoolCandidate> = {}): PoolCandidate => ({
  id: 1, name: '张三', base_city: '', years_of_experience: null, expected_salary: '', reserve_direction: null, reserve_tags: null, ai_match_score: 0, education: undefined, ...over,
} as unknown as PoolCandidate)

describe('what a vacancy says', () => {
  it('tells the direction from the title and the description, the first direction in the list winning', () => {
    expect(inferJobDirection(job({ title: '前端工程师' }))).toBe('前端')
    expect(inferJobDirection(job({ title: '工程师', job_description: '熟悉 Golang 与微服务' }))).toBe('后端')
    expect(inferJobDirection(job({ title: '算法工程师', job_description: '后端接口' }))).toBe('算法')
    expect(inferJobDirection(job({ title: '行政专员', job_description: '会务' }))).toBeNull()
  })

  it('reads the years asked for: "3 年以上" and "3-5 年", and nothing from a text without them', () => {
    expect(inferRequiredYears(job({ job_description: '3 年以上开发经验' }))).toBe(3)
    expect(inferRequiredYears(job({ job_description: '5年及以上' }))).toBe(5)
    expect(inferRequiredYears(job({ job_description: '2年+' }))).toBe(2)
    expect(inferRequiredYears(job({ job_description: '3-5 年经验' }))).toBe(3)
    expect(inferRequiredYears(job({ job_description: '三年以上' }))).toBeNull()
  })

  it('reads the degree asked for, the highest word first', () => {
    expect(inferRequiredDegree(job({ job_description: '硕士及以上，本科优先' }))).toBe('硕士')
    expect(inferRequiredDegree(job({ job_description: '本科' }))).toBe('本科')
    expect(inferRequiredDegree(job({ job_description: '专科以上' }))).toBe('大专')
    expect(inferRequiredDegree(job({ job_description: '不限' }))).toBeNull()
  })
})

describe('salary ranges', () => {
  it('takes the first two numbers as a range and one number as a point', () => {
    expect(parseSalaryRange('20-30K')).toEqual([20, 30])
    expect(parseSalaryRange('30k~20k')).toEqual([20, 30])
    expect(parseSalaryRange('25K')).toEqual([25, 25])
    expect(parseSalaryRange('面议')).toBeNull()
    expect(parseSalaryRange(null)).toBeNull()
  })
})

describe('ruleMatch', () => {
  it('weighs the direction 25, the city 20, the years 15, the degree 15, the salary 15 and the skills 25', () => {
    const j = job({ title: '前端工程师 React', base_location: '杭州', job_description: '3 年以上经验，本科', salary_min: 20, salary_max: 30 })
    const best = person({
      reserve_direction: '前端', base_city: '杭州', years_of_experience: 5, education: { highest_degree: '本科' }, expected_salary: '25K', reserve_tags: ['React'],
    })
    expect(ruleMatch(best, j)).toEqual({ score: 100, missing: [] })

    // each field wrong in turn costs exactly its weight (out of 115 here: direction 25 + city 20 + years 15 + degree 15 + salary 15 + skills 25 = 115)
    const total = 115
    const without = (over: Partial<PoolCandidate>, lost: number) => expect(ruleMatch({ ...best, ...over }, j).score).toBe(Math.round(((total - lost) / total) * 100))
    without({ reserve_direction: '后端' }, 25)
    without({ base_city: '北京' }, 20)
    without({ education: { highest_degree: '大专' } }, 15)
    without({ expected_salary: '40K' }, 15)
    without({ reserve_tags: ['Rust'] }, 25)
  })

  it('counts a part of the years asked for as that part', () => {
    const j = job({ job_description: '4 年以上', base_location: '杭州' })
    expect(ruleMatch(person({ years_of_experience: 2, base_city: '杭州' }), j).score).toBe(Math.round(((20 + 15 * 0.5) / 35) * 100))
  })

  it('counts the tags against at most three of them', () => {
    const j = job({ title: 'java spring redis', base_location: '杭州' })
    const p = person({ base_city: '杭州', reserve_tags: ['Java', 'Spring', 'Redis', 'Kafka'] })
    expect(ruleMatch(p, j).score).toBe(100) // 3 of the first three tags are in the text, 3 / min(4, 3) = 1
    expect(ruleMatch(person({ base_city: '杭州', reserve_tags: ['Java', 'Kafka'] }), j).score).toBe(Math.round(((20 + 25 * 0.5) / 45) * 100))
  })

  it('leaves a field the person has no value for out of the sum, and says which', () => {
    const j = job({ title: '前端工程师', base_location: '杭州', job_description: '3 年以上，本科', salary_min: 20, salary_max: 30 })
    const r = ruleMatch(person({ base_city: '杭州', reserve_direction: '前端' }), j)
    expect(r.score).toBe(100) // the two fields that could be compared are both right
    expect(r.missing).toEqual(['years', 'degree', 'salary', 'skills'])
  })

  it('treats the unknown city of a parsed resume as no city', () => {
    const r = ruleMatch(person({ base_city: '未知', reserve_direction: '前端' }), job({ title: '前端', base_location: '杭州' }))
    expect(r.missing).toContain('city')
    expect(r.score).toBeNull() // only the direction could be compared
  })

  it('counts the same district as 同城, and two districts as two cities even under one province', () => {
    const j = job({ title: '前端工程师', district_code: '330100', district_name: '浙江 / 杭州' })
    const here = person({ reserve_direction: '前端', district_code: '330100', district_name: '浙江 / 杭州' })
    // the title asks for skills and the record carries none, so only the city is weighed beside the direction
    expect(ruleMatch(here, j)).toEqual({ score: 100, missing: ['skills'] })
    // 宁波 is 杭州's province and still another city: the weight of the city is lost, nothing else
    const elsewhere = person({ reserve_direction: '前端', district_code: '330200', district_name: '浙江 / 宁波' })
    expect(ruleMatch(elsewhere, j).score).toBe(Math.round((25 / 45) * 100))
    expect(ruleMatch(elsewhere, j).missing).not.toContain('city')
    // a province on the vacancy's side is also a code, and it is not the city either
    expect(ruleMatch(here, job({ title: '前端', district_code: '330000', district_name: '浙江' })).score).toBe(Math.round((25 / 45) * 100))
  })

  it('falls back to the texts when only one side has a district code', () => {
    // the vacancy was typed by hand: the district's display name is what the text is compared with
    const typedJob = job({ title: '前端', base_location: '杭州' })
    expect(ruleMatch(person({ reserve_direction: '前端', district_code: '330100', district_name: '浙江 / 杭州' }), typedJob).score).toBe(100)
    expect(ruleMatch(person({ reserve_direction: '前端', district_code: '330100', district_name: '浙江 / 杭州' }), job({ title: '前端', base_location: '北京' })).score).toBe(Math.round((25 / 45) * 100))
    // the person was typed by hand and the vacancy is a district
    const codedJob = job({ title: '前端', district_code: '330100', district_name: '浙江 / 杭州' })
    expect(ruleMatch(person({ reserve_direction: '前端', base_city: '杭州' }), codedJob).score).toBe(100)
    expect(ruleMatch(person({ reserve_direction: '前端', base_city: '北京' }), codedJob).score).toBe(Math.round((25 / 45) * 100))
    // nothing to compare: the city is named as missing
    expect(ruleMatch(person({ reserve_direction: '前端' }), codedJob).missing).toContain('city')
  })

  it('gives no score when fewer than two fields could be compared', () => {
    expect(ruleMatch(person(), job({ title: '前端工程师', base_location: '杭州' })).score).toBeNull()
    expect(ruleMatch(person({ reserve_direction: '前端' }), job({ title: '前端工程师' })).score).toBeNull()
  })

  it('never takes the AI score of an earlier analysis for a rule score', () => {
    const p = person({ ai_match_score: 99 })
    const r = ruleMatch(p, job({ title: '前端工程师', base_location: '杭州', job_description: '3 年以上，本科', salary_min: 20, salary_max: 30 }))
    expect(r.score).toBeNull()
    expect(r.missing.length).toBeGreaterThan(0)
  })

  it('treats a vacancy without a salary as asking nothing of the salary', () => {
    const r = ruleMatch(person({ base_city: '杭州', reserve_direction: '前端' }), job({ title: '前端', base_location: '杭州' }))
    expect(r.missing).not.toContain('salary')
    expect(r.score).toBe(100)
  })

  it('compares the salary as ranges that overlap, open ended when the vacancy has only one bound', () => {
    const base = { base_city: '杭州', reserve_direction: '前端' }
    expect(ruleMatch(person({ ...base, expected_salary: '15-20K' }), job({ title: '前端', base_location: '杭州', salary_min: 20, salary_max: 30 })).score).toBe(100)
    expect(ruleMatch(person({ ...base, expected_salary: '35K' }), job({ title: '前端', base_location: '杭州', salary_min: 20, salary_max: 30 })).score).toBe(Math.round((45 / 60) * 100))
    expect(ruleMatch(person({ ...base, expected_salary: '50K' }), job({ title: '前端', base_location: '杭州', salary_min: 20 })).score).toBe(100)
  })

  it('is the matcher the dialog uses by default', () => {
    const j = job({ title: '前端', base_location: '杭州' })
    const p = person({ base_city: '杭州', reserve_direction: '前端' })
    expect(ruleMatcher.match(p, j)).toEqual(ruleMatch(p, j))
  })
})

describe('the tiers', () => {
  it('puts 85 and over as strong, 70 to 84 as worth considering, the rest as weak, and no score as not calculated', () => {
    expect(matchTier(100)).toBe('strong')
    expect(matchTier(85)).toBe('strong')
    expect(matchTier(84)).toBe('ok')
    expect(matchTier(70)).toBe('ok')
    expect(matchTier(69)).toBe('low')
    expect(matchTier(0)).toBe('low')
    expect(matchTier(null)).toBe('none')
  })
})

describe('the degree of a parsed resume', () => {
  it('is the highest degree, and empty for anything else', () => {
    expect(degreeOf({ highest_degree: '硕士' })).toBe('硕士')
    expect(degreeOf({ highest_degree: 5 })).toBe('')
    expect(degreeOf(null)).toBe('')
    expect(degreeOf('x')).toBe('')
    expect(degreeOf(undefined)).toBe('')
  })
})

describe('the filters of the dialog', () => {
  it('cuts the years at 3, 5 and 8 and drops a person with no years when a range is chosen', () => {
    expect(passesYears(2, '0-3')).toBe(true)
    expect(passesYears(3, '0-3')).toBe(false)
    expect(passesYears(3, '3-5')).toBe(true)
    expect(passesYears(5, '3-5')).toBe(false)
    expect(passesYears(7, '5-8')).toBe(true)
    expect(passesYears(8, '8+')).toBe(true)
    expect(passesYears(null, '0-3')).toBe(false)
    expect(passesYears(0, '0-3')).toBe(false)
    expect(passesYears(null, '')).toBe(true)
  })

  it('keeps a salary range when it reaches into the chosen band, and drops a person with no salary', () => {
    expect(passesSalary('15-20K', '0-20')).toBe(true)
    expect(passesSalary('25-35K', '0-20')).toBe(false)
    expect(passesSalary('10-20K', '20-30')).toBe(true)
    expect(passesSalary('30-35K', '20-30')).toBe(false)
    expect(passesSalary('25-32K', '30-40')).toBe(true)
    expect(passesSalary('45K', '40+')).toBe(true)
    expect(passesSalary('面议', '40+')).toBe(false)
    expect(passesSalary('', '')).toBe(true)
  })
})
