import { afterEach, describe, expect, it } from 'vitest'
import { screen } from '@testing-library/react'
import i18n from 'i18next'
import en from '@/locales/en.json'
import { renderWithProviders } from '@/test/render'
import { ImportDialog, type ImportResultBase } from './ImportDialog'

type Row = { name: string; action: 'created' | 'updated' | 'skipped' | 'error'; error?: string; error_code?: string; error_details?: Record<string, unknown> }

function renderResult(rows: Row[]) {
  const result: ImportResultBase<Row> = { total: rows.length, created: 0, updated: 0, skipped: 0, errors: rows.length, rows }
  renderWithProviders(
    <ImportDialog<{ name: string }, Row>
      open
      onClose={() => {}}
      title="导入"
      hint=""
      fileName=""
      onSelectFile={() => {}}
      rows={[]}
      previewColumns={[]}
      overwrite={false}
      onOverwriteChange={() => {}}
      overwriteLabel=""
      result={result}
      resultColumns={[{ header: '名称', render: (r) => r.name }]}
      loading={false}
      onSubmit={() => {}}
      sampleFileName="x.csv"
      sampleColumns={[]}
    />,
  )
}

afterEach(async () => {
  await i18n.changeLanguage('zh')
})

describe('ImportDialog result rows', () => {
  it("words a failed row by its error code in the user's language, with its details", async () => {
    i18n.addResourceBundle('en', 'translation', en, true, true)
    await i18n.changeLanguage('en')
    renderResult([
      { name: '项目甲', action: 'error', error: '找不到客户“甲公司”', error_code: 'PROJECT_IMPORT_CLIENT_NOT_FOUND', error_details: { client: '甲公司' } },
    ])
    expect(screen.getByText('Client "甲公司" not found.')).toBeInTheDocument()
    expect(screen.queryByText('找不到客户“甲公司”')).not.toBeInTheDocument()
  })

  it("shows the row's own text when it has no code, and a generic word when it has neither", () => {
    renderResult([
      { name: '甲', action: 'error', error: '该行导入失败' },
      { name: '乙', action: 'error' },
    ])
    expect(screen.getByText('该行导入失败')).toBeInTheDocument()
    expect(screen.getByText(i18n.t('importDialog.rowAction.error'))).toBeInTheDocument()
  })
})
