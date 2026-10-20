import { afterEach, describe, expect, it } from 'vitest'
import i18n from 'i18next'
import en from '@/locales/en.json'
import { apiErrorBody, apiErrorMessage, envelopeErrorMessage, importRowErrorMessage } from './apiError'

const fail = (error: unknown) => ({ response: { data: { success: false, error } } })

afterEach(async () => {
  await i18n.changeLanguage('zh')
})

describe('apiErrorMessage', () => {
  it("words a known code in the user's language rather than the server's text", () => {
    expect(apiErrorMessage(fail({ code: 'COMPANY_NAME_TAKEN', message: 'server text' }), 'fallback')).toBe('公司名称已存在')
  })

  it('fills the message from the details and shows a field by its label', () => {
    expect(apiErrorMessage(fail({ code: 'REQUEST_FIELD_REQUIRED', message: '请填写username', details: { field: 'username' } }), 'f'))
      .toBe('请填写用户名')
    expect(apiErrorMessage(fail({ code: 'INVOICE_FIELD_TOO_LONG', message: 'x', details: { field: 'bill_to_name', max: 255 } }), 'f'))
      .toBe('开票对象名称不能超过 255 个字符')
    expect(apiErrorMessage(fail({ code: 'INVOICE_ITEM_QUANTITY_INVALID', message: 'x', details: { item: 2, max: 1000000 } }), 'f'))
      .toBe('第 2 行数量必须是正数，最多两位小数，不超过 1000000')
  })

  it('shows a parameter by its label (errors.param, else the field of the same name, else its own name)', () => {
    i18n.addResourceBundle('zh', 'translation', { errors: { param: { brand_new_param: '新参数' } } }, true, true)
    expect(apiErrorMessage(fail({ code: 'REQUEST_PARAM_INVALID', message: 'x', details: { param: 'brand_new_param' } }), 'f'))
      .toBe('参数“新参数”缺失或不正确')
    expect(apiErrorMessage(fail({ code: 'REQUEST_PARAM_INVALID', message: 'x', details: { param: 'company_id' } }), 'f'))
      .toBe('参数“所属公司”缺失或不正确')
    expect(apiErrorMessage(fail({ code: 'REQUEST_PARAM_INVALID', message: 'x', details: { param: 'no_label_at_all' } }), 'f'))
      .toBe('参数“no_label_at_all”缺失或不正确')
  })

  it('labels a field that only a value of the wrong JSON type points at, and a query parameter', () => {
    expect(apiErrorMessage(fail({ code: 'REQUEST_FIELD_INVALID', message: 'x', details: { field: 'allocation_pct' } }), 'f')).toBe('投入比例的值不正确')
    expect(apiErrorMessage(fail({ code: 'REQUEST_PARAM_INVALID', message: 'x', details: { param: 'page_size' } }), 'f')).toBe('参数“每页条数”缺失或不正确')
  })

  it('shows a field without a label by its own name', () => {
    expect(apiErrorMessage(fail({ code: 'REQUEST_FIELD_INVALID', message: 'x', details: { field: 'brand_new' } }), 'f')).toBe('brand_new的值不正确')
  })

  it('words the code in English when the user reads English', async () => {
    i18n.addResourceBundle('en', 'translation', en, true, true)
    await i18n.changeLanguage('en')
    expect(apiErrorMessage(fail({ code: 'REQUEST_FIELD_REQUIRED', message: '请填写username', details: { field: 'username' } }), 'f'))
      .toBe('Username is required.')
    expect(apiErrorMessage(fail({ code: 'EMPLOYEE_NO_TAKEN', message: '工号已存在' }), 'f')).toBe('This employee number already exists.')
  })

  it("falls back to the server's message for a code without a wording, then to the caller's fallback", () => {
    expect(apiErrorMessage(fail({ code: 'SOMETHING_NEW', message: '新的错误' }), 'fallback')).toBe('新的错误')
    expect(apiErrorMessage(fail({ message: '公司下仍有员工' }), 'fallback')).toBe('公司下仍有员工')
    expect(apiErrorMessage(fail({ code: 'SOMETHING_NEW' }), 'fallback')).toBe('fallback')
  })

  it("never shows a JavaScript error's own text", () => {
    expect(apiErrorMessage(new Error('Request failed with status code 400'), 'fallback')).toBe('fallback')
    expect(apiErrorMessage({ message: 'Network Error', response: { data: new Blob() } }, 'fallback')).toBe('fallback')
    expect(apiErrorMessage(null, 'fallback')).toBe('fallback')
    expect(apiErrorMessage(undefined, 'fallback')).toBe('fallback')
  })
})

describe('apiErrorBody', () => {
  it('returns the envelope error of an axios error', () => {
    expect(apiErrorBody(fail({ code: 'X' }))).toEqual({ code: 'X' })
    expect(apiErrorBody(new Error('x'))).toBeUndefined()
  })
})

describe('envelopeErrorMessage', () => {
  it('words the error of a success:false envelope', () => {
    expect(envelopeErrorMessage({ error: { code: 'AUTH_ROLE_CODE_TAKEN', message: 'x' } }, 'f')).toBe('角色编码已存在')
    expect(envelopeErrorMessage({ error: { message: '服务器文案' } }, 'f')).toBe('服务器文案')
    expect(envelopeErrorMessage({}, 'f')).toBe('f')
    expect(envelopeErrorMessage(undefined, 'f')).toBe('f')
  })
})

describe('importRowErrorMessage', () => {
  it('words a row by its error_code and error_details', () => {
    expect(importRowErrorMessage({ error: 'x', error_code: 'PROJECT_IMPORT_CLIENT_NOT_FOUND', error_details: { client: '甲公司' } }, 'f'))
      .toBe('找不到客户“甲公司”')
  })
  it("falls back to the row's text, then to the fallback", () => {
    expect(importRowErrorMessage({ error: '该行导入失败' }, 'f')).toBe('该行导入失败')
    expect(importRowErrorMessage({}, 'f')).toBe('f')
  })
})
