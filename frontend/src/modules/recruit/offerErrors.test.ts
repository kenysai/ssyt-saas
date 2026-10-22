import { describe, expect, it } from 'vitest'
import i18n from 'i18next'
import { errorMessage } from './utils'

const t = i18n.getFixedT('zh')
const failure = (code: string, details?: unknown) => ({ response: { status: 400, data: { success: false, error: { code, message: 'server words', details } } } })

describe('errorMessage for the offer codes', () => {
  it('puts the tries left into the wrong-digits wording', () => {
    expect(errorMessage(t, failure('RECRUIT_OFFER_PHONE_MISMATCH', { remaining: 3 }), 'x')).toBe('手机号中间4位不正确，还可尝试 3 次')
  })

  it('puts the size limit into the too-large wording', () => {
    expect(errorMessage(t, failure('RECRUIT_OFFER_SIGNATURE_TOO_LARGE', { max_kb: 200 }), 'x')).toBe('签名图片不能超过 200 KB')
  })

  it('words the dead-link codes without details', () => {
    expect(errorMessage(t, failure('RECRUIT_OFFER_LINK_EXPIRED'), 'x')).toBe('链接已过期，请联系 HR 重新生成')
    expect(errorMessage(t, failure('RECRUIT_OFFER_LINK_LOCKED'), 'x')).toBe('验证次数过多，请联系 HR 重新生成链接')
  })

  it('words the pooled-candidate and open-offer refusals', () => {
    expect(errorMessage(t, failure('RECRUIT_OFFER_CANDIDATE_UNAVAILABLE'), 'x')).toContain('储备人才库')
    expect(errorMessage(t, failure('RECRUIT_POOL_HAS_OPEN_OFFER'), 'x')).toContain('已发出的 Offer')
    expect(errorMessage(t, failure('RECRUIT_OFFER_BODY_TOO_LARGE'), 'x')).toBe('提交的内容太大')
  })

  it('names a field the way the offer screens do when asked to', () => {
    const err = failure('RECRUIT_FIELD_TOO_LONG', { field: 'reason', max: 64 })
    expect(errorMessage(t, err, 'x')).toContain('储备原因') // elsewhere "reason" is the reserve reason
    expect(errorMessage(t, err, 'x', 'offer')).toContain('原因')
    expect(errorMessage(t, err, 'x', 'offer')).not.toContain('储备')
    expect(errorMessage(t, failure('RECRUIT_FIELD_TOO_LONG', { field: 'position', max: 128 }), 'x', 'offer')).toContain('岗位')
  })

  it('falls back to the caller\'s words for an error without a code', () => {
    expect(errorMessage(t, new Error('Network Error'), '提交失败')).toBe('提交失败')
  })
})
