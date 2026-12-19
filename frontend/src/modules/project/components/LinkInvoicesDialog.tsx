import { useMemo, useState } from 'react'
import { Button, Form, Input, Modal, Select } from 'antd'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Box, Text } from '@/ui'
import { SearchIcon } from '@/ui/icons'
import { useToast } from '@/components'
import { apiErrorMessage } from '@/utils/apiError'
import { dateOnly } from '@/utils/date'
import { useDebouncedValue } from '@/hooks/useDebouncedValue'
import { invoiceApi, type Invoice } from '@/modules/invoice/api'

// Filing invoices that were issued before this project link existed (or without one) under the project. The
// candidates are read by keyword because a project's own number would hide the very invoices being looked for.
export function LinkInvoicesDialog({ project, onClose }: { project: { id: number; name: string }; onClose: () => void }) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [form] = Form.useForm<{ project: string[] }>()
  const [keyword, setKeyword] = useState('')
  const debouncedKeyword = useDebouncedValue(keyword)
  const picked: string[] = Form.useWatch('project', form) ?? []

  const { data: candidatesData, isFetching } = useQuery({
    queryKey: ['invoices', 'link-candidates', debouncedKeyword],
    queryFn: () => invoiceApi.list({ keyword: debouncedKeyword || undefined, page: 1, page_size: 50 }),
  })
  // What can still be attached: everything the search finds that this project does not already list, the ones no
  // project has claimed yet first (they are the ones usually looked for here).
  const candidates = useMemo(() => {
    const items = candidatesData?.success ? candidatesData.data.items : []
    return items
      .filter((inv) => inv.project_id !== project.id)
      .sort((a, b) => Number(a.project_id !== null) - Number(b.project_id !== null))
  }, [candidatesData, project.id])
  const candidateTotal = candidatesData?.success ? candidatesData.data.total : 0

  const linkMutation = useMutation({
    mutationFn: (ids: number[]) => Promise.all(ids.map((id) => invoiceApi.setProject(id, project.id))),
    onSuccess: (done) => {
      toast.success(t('projectLink.linkInvoicesDone', { count: done.length }))
      queryClient.invalidateQueries({ queryKey: ['invoices'] })
      onClose()
      form.resetFields()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('projectLink.linkInvoicesFailed'))),
  })

  return (
    <Modal
      open
      title={t('projectLink.linkInvoicesTitle', { name: project.name })}
      width={480}
      onCancel={onClose}
      footer={[
        <Button key="cancel" onClick={onClose}>{t('common.action.cancel')}</Button>,
        <Button key="ok" type="primary" disabled={picked.length === 0 || linkMutation.isPending} onClick={() => form.submit()}>
          {t('common.action.save')}
        </Button>,
      ]}
    >
      <Form form={form} layout="vertical" onFinish={({ project: ids }) => linkMutation.mutate(ids.map(Number))}>
        <Text variant="body2" color="text.secondary" sx={{ mb: 2, display: 'block' }}>{t('projectLink.linkInvoicesHint')}</Text>
        {/* Narrowing the list is not a value of the form: the search word is read, then thrown away. */}
        <Input
          placeholder={t('projectLink.linkInvoicesSearch')}
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          style={{ marginBottom: 16 }}
          prefix={<SearchIcon aria-hidden />}
        />
        <Form.Item name="project" label={t('invoice.field.project')}>
          <Select
            mode="multiple"
            loading={isFetching}
            optionFilterProp="label"
            placeholder={t('invoice.column.invoiceNo')}
            notFoundContent={t('projectLink.linkInvoicesEmpty')}
            options={candidates.map((inv) => ({ value: String(inv.id), label: inv.invoice_no, invoice: inv }))}
            optionRender={(option) => {
              const inv = option.data.invoice as Invoice
              return (
                <Box sx={{ minWidth: 0 }}>
                  <Text variant="body2" noWrap>{inv.invoice_no} · {inv.bill_to_name}</Text>
                  <Text variant="caption" color="text.secondary" noWrap component="div">
                    {dateOnly(inv.invoice_date)} · {inv.currency} {inv.total}
                    {inv.project_name ? ` · ${t('projectLink.linkInvoicesLinked', { project: inv.project_name })}` : ''}
                  </Text>
                </Box>
              )
            }}
          />
        </Form.Item>
        {candidateTotal > candidates.length && (
          <Text variant="caption" color="text.secondary" sx={{ mt: 1, display: 'block' }}>
            {t('projectLink.linkInvoicesMore', { total: candidateTotal, shown: candidates.length })}
          </Text>
        )}
      </Form>
    </Modal>
  )
}
