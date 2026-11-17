import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, AutoComplete, Button, Checkbox, Form, Input, Modal, Select } from 'antd'
import { AddIcon, DeleteIcon, ProjectImportIcon } from '@/ui/icons'
import { Box, Table, Td, Text, Th, type Sx } from '@/ui'
import { InfoHint, useToast } from '@/components'
import { apiErrorMessage } from '@/utils/apiError'
import { CURRENCIES, MAX_INVOICE_ITEMS, downloadInvoicePdf, invoiceApi, type CreateInvoiceRequest, type Invoice, type InvoiceDetail } from '../api'
import { projectApi } from '@/modules/project/api'
import { allocationApi } from '@/modules/allocation/api'
import { useAuthStore } from '@/store/authStore'
import type { FormDraft, ItemDraft } from '../draft'
import { computeTotals, formatMoney, parseHundredths } from '../calc'
import { draftFromInvoice, filterParties, findParty, initialForm, newItem } from '../draft'
import { useFormValues } from '@/hooks/useFormValues'
import { clientLabel } from '@/components'

// MUI's 12-column grid as plain CSS: two and three fields to a row from `sm` and `md` up, one below.
const GRID: Sx = { display: 'grid', gridTemplateColumns: 'repeat(12, minmax(0, 1fr))', columnGap: 2, rowGap: 2 }
const FULL: Sx = { gridColumn: '1 / -1' }
const HALF: Sx = { gridColumn: { xs: '1 / -1', sm: 'span 6' } }
const QUARTER: Sx = { gridColumn: { xs: 'span 6', sm: 'span 3' } }
const THIRD: Sx = { gridColumn: { xs: '1 / -1', sm: 'span 6', md: 'span 4' } }
// The rows are spaced by the grid itself, so an item brings no margin of its own.
const NO_ITEM_MARGIN = { marginBottom: 0 }

function SectionTitle({ children, first }: { children: ReactNode; first?: boolean }) {
  return (
    <Text
      variant="subtitle2"
      color="text.secondary"
      sx={{ gridColumn: '1 / -1', borderBottom: 1, borderColor: 'divider', pb: 0.5, mt: first ? 0 : 1 }}
    >
      {children}
    </Text>
  )
}

// What the invoice form holds: the fields of a draft (see draft.ts), and whether the Bill To is worth keeping as a
// saved customer. The rows of the invoice are not part of it: they are drawn beside it and checked when it is sent.
interface InvoiceValues extends FormDraft {
  saveParty: boolean
}

// copyFrom: an issued invoice this one starts from (see draftFromInvoice); the parent remounts the form for each copy.
export function InvoiceForm({ copyFrom }: { copyFrom?: InvoiceDetail }) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const canManageSellers = useAuthStore((s) => s.hasPermission('invoice:manage-sellers'))
  const [start] = useState(() => (copyFrom ? draftFromInvoice(copyFrom, copyFrom.seller_id !== null ? [copyFrom.seller_id] : []) : null))
  // The fields live in the form: it holds the values, marks the seller and the Bill To when they are missing, and
  // hands over only a filled form.
  const [form] = Form.useForm<InvoiceValues>()
  // What the form starts at: the copied invoice's draft, or a clean one. The first render answers with it, before the
  // form has said anything.
  const initialValues = useMemo<InvoiceValues>(() => ({ ...(start?.form ?? initialForm()), saveParty: true }), [start])
  const values = useFormValues(form, initialValues)
  const [items, setItems] = useState<ItemDraft[]>(() => start?.items ?? [newItem()])
  const [issued, setIssued] = useState<Invoice | null>(null)
  const [sellerGone, setSellerGone] = useState(false)
  const [searchParams, setSearchParams] = useSearchParams()
  const urlProjectId = Number(searchParams.get('project_id')) || null
  // The import dialog holds its own values too; which of its two answers was taken is what the ref says.
  const [importForm] = Form.useForm<{ project_id: string; month: string }>()
  // The project the dialog is pointed at: the form's own value and, while the watcher has not spoken yet, the store
  // itself, so the first render of the dialog already knows the project the address bar handed over. The watched copy
  // is what says when to draw it again.
  const watchedImportProject = Form.useWatch('project_id', importForm)
  const importProjectId = watchedImportProject ?? importForm.getFieldValue('project_id') ?? ''
  const importWithMembers = useRef(false)
  const [importDialogOpen, setImportDialogOpen] = useState(false)
  const appliedUrlProject = useRef(false)
  // The project this invoice is issued for: its own invoicing entity then decides the Bill To.
  const [projectId, setProjectId] = useState<number | null>(urlProjectId ?? copyFrom?.project_id ?? null)

  const { data: sellersData } = useQuery({ queryKey: ['invoices', 'sellers'], queryFn: invoiceApi.listSellers })
  const sellers = useMemo(() => (sellersData?.success ? sellersData.data : []), [sellersData])
  const { data: partiesData } = useQuery({ queryKey: ['invoices', 'parties'], queryFn: invoiceApi.listParties })
  const parties = useMemo(() => (partiesData?.success ? partiesData.data : []), [partiesData])

  const { data: projectsData } = useQuery({
    queryKey: ['projects', 'invoice-import'],
    queryFn: () => projectApi.list({ page: 1, page_size: 200 }),
    enabled: importDialogOpen || projectId !== null,
  })
  const projectList = useMemo(() => (projectsData?.success ? projectsData.data.items : []), [projectsData])

  const selectedImportProject = useMemo(
    () => projectList.find((p) => String(p.id) === importProjectId) ?? null,
    [projectList, importProjectId],
  )
  const issuedForProject = useMemo(
    () => projectList.find((p) => p.id === projectId) ?? null,
    [projectList, projectId],
  )
  const projectParty = issuedForProject?.invoice_party ?? null
  // The saved customers to offer for the Bill To: the ones the typed text matches, the way the list always offered them.
  // `title` is the name alone: the option itself draws two lines, so the popup's tooltip (and the specs) need the name.
  const billNameOptions = useMemo(
    () =>
      filterParties(parties, values.billName).map((p) => ({
        value: p.name,
        title: p.name,
        label: (
          <Box sx={{ minWidth: 0 }}>
            <Text variant="body2" noWrap>{p.name}{p.note ? ` · ${p.note}` : ''}</Text>
            <Text variant="caption" color="text.secondary" noWrap component="div">{p.address.split('\n')[0]}</Text>
          </Box>
        ),
      })),
    [parties, values.billName],
  )

  // A project's entity fills the Bill To and stays read-only: the entity is one text, shared by every project that
  // invoices to it, so it is changed in the project (or the invoicing tool), not here.
  useEffect(() => {
    if (!projectParty || values.billName.trim() !== '') return
    form.setFieldsValue({ billName: projectParty.name, billAddress: projectParty.address })
  }, [projectParty, values.billName, form])

  const { data: importMembersData } = useQuery({
    queryKey: ['allocations', 'by-project', selectedImportProject?.id],
    queryFn: () => allocationApi.listAssignments({ project_id: selectedImportProject!.id, status: 'active', page: 1, page_size: 100 }),
    enabled: !!selectedImportProject,
  })
  const activeImportMembers = useMemo(
    () => (importMembersData?.success ? importMembersData.data.items : []).filter((a) => a.status === 'active'),
    [importMembersData],
  )

  useEffect(() => {
    if (!urlProjectId || appliedUrlProject.current) return
    appliedUrlProject.current = true
    importForm.setFieldsValue({ project_id: String(urlProjectId) })
    setImportDialogOpen(true)
    setSearchParams({}, { replace: true })
  }, [urlProjectId, setSearchParams, importForm])

  const applyProjectImport = (includeMembers: boolean) => {
    if (!selectedImportProject) return
    setProjectId(selectedImportProject.id)
    const clientName = selectedImportProject.client?.name || selectedImportProject.name
    // The project's own entity decides what the invoice is made out to; the client details are the fallback.
    const party = selectedImportProject.invoice_party
    const matchedParty = party ?? parties.find((p) => p.name === clientName)
    const fallbackAddress = [
      selectedImportProject.client?.address,
      selectedImportProject.client?.contact_person,
      selectedImportProject.client?.contact_phone,
      selectedImportProject.client?.contact_email,
    ].filter(Boolean).join(' / ')
    set({
      billName: party?.name ?? clientName,
      billAddress: matchedParty?.address || fallbackAddress || form.getFieldValue('billAddress'),
      poNumber: selectedImportProject.code || form.getFieldValue('poNumber'),
      salesperson: selectedImportProject.owner?.name || form.getFieldValue('salesperson'),
    })
    if (includeMembers && activeImportMembers.length > 0) {
      const nextItems: ItemDraft[] = activeImportMembers.slice(0, MAX_INVOICE_ITEMS).map((m) => ({
        quantity: String(Number((m.allocation_pct / 100).toFixed(2)) || 1),
        description: t('projectLink.memberItemTemplate', {
          project: selectedImportProject.name,
          name: m.employee?.name || `#${m.employee_id}`,
          role: m.role || m.project_level || '-',
          pct: m.allocation_pct,
          month: importForm.getFieldValue('month'),
        }),
        unit_price: '0',
      }))
      setItems(nextItems)
    } else if (items.length === 1 && !items[0].description.trim()) {
      setItems([
        {
          quantity: '1',
          description: t('projectLink.projectServiceTemplate', {
            project: selectedImportProject.name,
            code: selectedImportProject.code || '-',
          }),
          unit_price: selectedImportProject.contract_amount != null ? String(selectedImportProject.contract_amount) : '0',
        },
      ])
    }
    setImportDialogOpen(false)
    toast.success(t('projectLink.importedToast', { name: selectedImportProject.name }))
  }

  // Start from the default seller (the list puts it first) and take its number suffix; the
  // suffix stays editable for this one invoice. A copied invoice keeps its seller and suffix, unless
  // that seller is gone: then the default seller is used and the user is told.
  useEffect(() => {
    if (sellers.length === 0 || sellers.some((s) => String(s.id) === values.sellerId)) return
    if (values.sellerId) setSellerGone(true)
    form.setFieldsValue({ sellerId: String(sellers[0].id), suffix: form.getFieldValue('suffix') || sellers[0].invoice_suffix })
  }, [sellers, values.sellerId, form])

  const set = (patch: Partial<InvoiceValues>) => form.setFieldsValue(patch)
  const setItem = (i: number, patch: Partial<ItemDraft>) => setItems((list) => list.map((it, n) => (n === i ? { ...it, ...patch } : it)))

  const totals = useMemo(() => computeTotals(items, values.taxRate, values.shipping), [items, values.taxRate, values.shipping])

  const createMutation = useMutation({
    mutationFn: (body: CreateInvoiceRequest) => invoiceApi.create(body),
    onSuccess: async (res) => {
      if (!res.success) return
      queryClient.invalidateQueries({ queryKey: ['invoices'] })
      setIssued(res.data)
      try {
        await downloadInvoicePdf(res.data.id, res.data.invoice_no)
      } catch {
        toast.error(t('invoice.toast.downloadFailed'))
      }
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('invoice.toast.issueFailed'))),
  })

  // The form has already refused an invoice without a seller or a Bill To, and read the two money boxes as numbers;
  // the rows of the invoice are not part of the form, so it is here that they are checked.
  const handleSubmit = (values: InvoiceValues) => {
    const itemsOk = items.every((it) => {
      const qty = parseHundredths(it.quantity)
      return it.description.trim() !== '' && qty !== null && qty > 0 && parseHundredths(it.unit_price) !== null
    })
    if (!itemsOk) {
      toast.error(t('invoice.message.invalidItems'))
      return
    }
    createMutation.mutate({
      seller_id: Number(values.sellerId),
      invoice_date: values.invoiceDate,
      invoice_suffix: values.suffix.trim() || undefined,
      currency: values.currency,
      bill_to: { name: values.billName, address: values.billAddress },
      ship_to: values.shipSame ? undefined : { name: values.shipName, address: values.shipAddress },
      comments: values.comments || undefined,
      salesperson: values.salesperson || undefined,
      po_number: values.poNumber || undefined,
      ship_date: values.shipDate || undefined,
      ship_via: values.shipVia || undefined,
      fob_point: values.fobPoint || undefined,
      terms: values.terms || undefined,
      items: items.map((it) => ({ quantity: Number(it.quantity), description: it.description, unit_price: Number(it.unit_price) })),
      tax_rate: Number(values.taxRate),
      shipping: Number(values.shipping),
      // The box is only drawn for a customer that is not saved yet, and a field that is not on screen is not part of
      // what a save hands over: the answer is read from the form, where it is ticked by default.
      save_party: form.getFieldValue('saveParty') ?? true,
      project_id: projectId ?? undefined,
    })
  }

  const closeIssued = () => {
    setIssued(null)
    setProjectId(null)
    importForm.setFieldsValue({ project_id: '' })
    // The next invoice starts clean but keeps the seller, currency and date.
    form.setFieldsValue({
      ...initialForm(),
      sellerId: form.getFieldValue('sellerId'),
      suffix: form.getFieldValue('suffix'),
      currency: form.getFieldValue('currency'),
      invoiceDate: form.getFieldValue('invoiceDate'),
    })
    setItems([newItem()])
  }

  if (sellersData?.success && sellers.length === 0) {
    return <Alert type="info" title={t(canManageSellers ? 'invoice.message.noSeller' : 'invoice.message.noSellerAsk')} />
  }

  return (
    <Box sx={{ maxWidth: 960 }}>
      {copyFrom && (
        <Alert
          type={copyFrom.status === 'void' ? 'warning' : 'info'}
          style={{ marginBottom: 16 }}
          title={
            <>
              {t(copyFrom.status === 'void' ? 'invoice.message.copyVoidHint' : 'invoice.message.copyHint', { no: copyFrom.invoice_no })}
              {sellerGone && ` ${t('invoice.message.copySellerGone')}`}
            </>
          }
        />
      )}
      <Box sx={{ display: 'flex', justifyContent: 'flex-end', mb: 1.5 }}>
        <Button
          size="small"
          icon={<ProjectImportIcon aria-hidden />}
          onClick={() => setImportDialogOpen(true)}
        >
          {t('projectLink.importFromProject')}
        </Button>
      </Box>
      <Form form={form} layout="vertical" onFinish={handleSubmit} initialValues={initialValues}>
        <Box sx={GRID}>
          <SectionTitle first>{t('invoice.label.sectionBasic')}</SectionTitle>
          <Box sx={HALF}>
            <Form.Item
              name="sellerId"
              label={t('invoice.field.seller')}
              rules={[{ required: true, message: t('common.toast.requiredFields') }]}
              style={NO_ITEM_MARGIN}
            >
              <Select
                onChange={(value: string) => {
                  const seller = sellers.find((s) => String(s.id) === value)
                  set({ sellerId: value, suffix: seller?.invoice_suffix ?? form.getFieldValue('suffix') })
                }}
                options={sellers.map((s) => ({ value: String(s.id), label: s.name }))}
              />
            </Form.Item>
          </Box>
          <Box sx={QUARTER}>
            <Form.Item
              name="invoiceDate"
              label={t('invoice.field.invoiceDate')}
              rules={[{ required: true, message: t('common.toast.requiredFields') }]}
              style={NO_ITEM_MARGIN}
            >
              <Input type="date" />
            </Form.Item>
          </Box>
          <Box sx={QUARTER}>
            <Form.Item name="suffix" label={t('invoice.field.suffix')} style={NO_ITEM_MARGIN}>
              <Input maxLength={10} placeholder={t('invoice.placeholder.suffix')} />
            </Form.Item>
          </Box>
          <Box sx={HALF}>
            <Form.Item name="currency" label={t('invoice.field.currency')} style={NO_ITEM_MARGIN}>
              <Select options={CURRENCIES.map((c) => ({ value: c.code, label: `${c.code} (${c.symbol})` }))} />
            </Form.Item>
          </Box>

          <SectionTitle>
            {t('invoice.label.sectionCustomer')}
            {projectParty && (
              <InfoHint title={t('invoice.message.billToFromProject', { name: issuedForProject?.name ?? '', party: projectParty.name })} />
            )}
          </SectionTitle>
          {projectId !== null && !projectParty && (
            <Box sx={FULL}>
              <Alert type="warning" title={t('invoice.message.projectWithoutParty', { name: issuedForProject?.name ?? '' })} />
            </Box>
          )}
          <Box sx={HALF}>
            {/* Typed freely or picked from the saved customers; a pick fills in the address too, and both stay editable.
                A project's entity is not editable here: it is one text shared by every project invoicing to it. */}
            <Form.Item
              name="billName"
              label={`${t('invoice.label.billTo')} - ${t('invoice.field.name')}`}
              rules={[{ required: true, message: t('common.toast.requiredFields') }]}
              style={NO_ITEM_MARGIN}
            >
              <AutoComplete
                disabled={!!projectParty}
                options={billNameOptions}
                placeholder={t('invoice.placeholder.billName')}
                onSelect={(value: string) => {
                  const picked = parties.find((p) => p.name === value)
                  if (picked) set({ billName: picked.name, billAddress: picked.address })
                }}
              />
            </Form.Item>
          </Box>
          <Box sx={HALF}>
            <Form.Item
              name="billAddress"
              label={`${t('invoice.label.billTo')} - ${t('invoice.field.address')}`}
              style={NO_ITEM_MARGIN}
            >
              <Input.TextArea autoSize={{ minRows: 2 }} readOnly={!!projectParty} placeholder={t('invoice.placeholder.billAddress')} />
            </Form.Item>
          </Box>
          {values.billName.trim() !== '' && !findParty(parties, values.billName, values.billAddress) && (
            <Box sx={FULL}>
              <Form.Item name="saveParty" valuePropName="checked" style={NO_ITEM_MARGIN}>
                <Checkbox>{t('invoice.field.saveParty')}</Checkbox>
              </Form.Item>
            </Box>
          )}
          <Box sx={FULL}>
            <Form.Item name="shipSame" valuePropName="checked" style={NO_ITEM_MARGIN}>
              <Checkbox>{t('invoice.field.shipSame')}</Checkbox>
            </Form.Item>
          </Box>
          {!values.shipSame && (
            <>
              <Box sx={HALF}>
                <Form.Item name="shipName" label={`${t('invoice.label.shipTo')} - ${t('invoice.field.name')}`} style={NO_ITEM_MARGIN}>
                  <Input maxLength={255} />
                </Form.Item>
              </Box>
              <Box sx={HALF}>
                <Form.Item name="shipAddress" label={`${t('invoice.label.shipTo')} - ${t('invoice.field.address')}`} style={NO_ITEM_MARGIN}>
                  <Input.TextArea autoSize={{ minRows: 2 }} />
                </Form.Item>
              </Box>
            </>
          )}

          <SectionTitle>{t('invoice.label.sectionOrder')}</SectionTitle>
          {([
            ['salesperson', 'salesperson'], ['poNumber', 'poNumber'], ['shipVia', 'shipVia'], ['fobPoint', 'fobPoint'], ['terms', 'terms'],
          ] as const).map(([key, label]) => (
            <Box key={key} sx={THIRD}>
              <Form.Item name={key} label={t(`invoice.field.${label}`)} style={NO_ITEM_MARGIN}>
                <Input />
              </Form.Item>
            </Box>
          ))}
          <Box sx={THIRD}>
            <Form.Item name="shipDate" label={t('invoice.field.shipDate')} style={NO_ITEM_MARGIN}>
              <Input type="date" />
            </Form.Item>
          </Box>
          <Box sx={FULL}>
            <Form.Item name="comments" label={t('invoice.field.comments')} style={NO_ITEM_MARGIN}>
              <Input.TextArea autoSize={{ minRows: 2 }} />
            </Form.Item>
          </Box>

          <SectionTitle>{t('invoice.label.sectionItems')}</SectionTitle>
          <Box sx={FULL}>
            <Table>
              <thead>
                <tr>
                  <Th sx={{ width: 110 }}>{t('invoice.field.quantity')}</Th>
                  <Th>{t('invoice.field.description')}</Th>
                  <Th sx={{ width: 150 }}>{t('invoice.field.unitPrice')}</Th>
                  <Th align="right" sx={{ width: 150 }}>{t('invoice.field.amount')}</Th>
                  <Th sx={{ width: 48 }} />
                </tr>
              </thead>
              <tbody>
                {items.map((it, i) => (
                  <tr key={i}>
                    <Td>
                      <Input value={it.quantity} inputMode="decimal" aria-label={`${t('invoice.field.quantity')} ${i + 1}`}
                        onChange={(e) => setItem(i, { quantity: e.target.value })} />
                    </Td>
                    <Td>
                      <Input.TextArea autoSize={{ minRows: 1 }} value={it.description} aria-label={`${t('invoice.field.description')} ${i + 1}`}
                        onChange={(e) => setItem(i, { description: e.target.value })} />
                    </Td>
                    <Td>
                      <Input value={it.unit_price} inputMode="decimal" aria-label={`${t('invoice.field.unitPrice')} ${i + 1}`}
                        onChange={(e) => setItem(i, { unit_price: e.target.value })} />
                    </Td>
                    <Td align="right">{totals.amounts[i] === null ? '-' : formatMoney(values.currency, totals.amounts[i]!)}</Td>
                    <Td>
                      {items.length > 1 && (
                        <Button type="text" size="small" aria-label={`${t('invoice.action.removeItem')} ${i + 1}`}
                          icon={<DeleteIcon aria-hidden />} onClick={() => setItems((list) => list.filter((_, n) => n !== i))} />
                      )}
                    </Td>
                  </tr>
                ))}
              </tbody>
            </Table>
            <Button icon={<AddIcon aria-hidden />} style={{ marginTop: 8 }} disabled={items.length >= MAX_INVOICE_ITEMS} onClick={() => setItems((list) => [...list, newItem()])}>
              {t('invoice.action.addItem')}
            </Button>
            {items.length >= MAX_INVOICE_ITEMS && (
              <Text variant="caption" color="text.secondary" sx={{ ml: 1 }}>{t('invoice.message.maxItems', { max: MAX_INVOICE_ITEMS })}</Text>
            )}
          </Box>

          <SectionTitle>{t('invoice.label.sectionTotals')}</SectionTitle>
          <Box sx={QUARTER}>
            <Form.Item name="taxRate" label={t('invoice.field.taxRate')} style={NO_ITEM_MARGIN} rules={[{
              validator: (_, value: string) => (parseHundredths(String(value ?? '')) === null
                ? Promise.reject(new Error(t('invoice.message.invalidNumber', { field: t('invoice.field.taxRate') })))
                : Promise.resolve()),
            }]}>
              <Input inputMode="decimal" />
            </Form.Item>
          </Box>
          <Box sx={QUARTER}>
            <Form.Item name="shipping" label={t('invoice.field.shipping')} style={NO_ITEM_MARGIN} rules={[{
              validator: (_, value: string) => (parseHundredths(String(value ?? '')) === null
                ? Promise.reject(new Error(t('invoice.message.invalidNumber', { field: t('invoice.field.shipping') })))
                : Promise.resolve()),
            }]}>
              <Input inputMode="decimal" />
            </Form.Item>
          </Box>
          <Box sx={HALF}>
            <Box sx={{ display: 'grid', gridTemplateColumns: '1fr auto', columnGap: 3, rowGap: 0.5, justifyContent: 'end' }}>
              <Text color="text.secondary">{t('invoice.field.subtotal')}</Text>
              <Text align="right">{formatMoney(values.currency, totals.subtotal)}</Text>
              <Text color="text.secondary">{t('invoice.field.tax')}</Text>
              <Text align="right">{formatMoney(values.currency, totals.tax)}</Text>
              <Text color="text.secondary">{t('invoice.field.shipping')}</Text>
              <Text align="right">{formatMoney(values.currency, totals.shipping)}</Text>
              <Text sx={{ fontWeight: 700 }}>{t('invoice.field.total')}</Text>
              <Text sx={{ fontWeight: 700 }} align="right" data-testid="invoice-total">{formatMoney(values.currency, totals.total)}</Text>
            </Box>
          </Box>
        </Box>

        <Box sx={{ mt: 3, display: 'flex', gap: 1 }}>
          <Button type="primary" onClick={() => form.submit()} disabled={createMutation.isPending}>{t('invoice.action.generate')}</Button>
        </Box>
      </Form>

      <Modal
        open={!!issued}
        title={t('invoice.dialog.issuedTitle')}
        // the dialog's own "close" is the footer button; a second one in the corner would share its name
        closable={false}
        onCancel={closeIssued}
        footer={[
          <Button key="download" onClick={() => issued && downloadInvoicePdf(issued.id, issued.invoice_no).catch(() => toast.error(t('invoice.toast.downloadFailed')))}>
            {t('invoice.action.download')}
          </Button>,
          <Button key="close" type="primary" onClick={closeIssued}>{t('invoice.action.close')}</Button>,
        ]}
      >
        {issued && <Text>{t('invoice.dialog.issuedBody', { no: issued.invoice_no, total: formatMoney(issued.currency, Math.round(issued.total * 100)) })}</Text>}
      </Modal>

      <Modal
        open={importDialogOpen}
        title={t('projectLink.importDialogTitle')}
        width={480}
        onCancel={() => setImportDialogOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setImportDialogOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button key="client" disabled={!selectedImportProject} onClick={() => { importWithMembers.current = false; importForm.submit() }}>
            {t('projectLink.importClientOnly')}
          </Button>,
          <Button key="members" type="primary" disabled={!selectedImportProject} onClick={() => { importWithMembers.current = true; importForm.submit() }}>
            {t('projectLink.importWithMembers', { count: activeImportMembers.length })}
          </Button>,
        ]}
      >
        <Form
          form={importForm}
          layout="vertical"
          onFinish={() => applyProjectImport(importWithMembers.current)}
          initialValues={{ project_id: '', month: new Date().toISOString().slice(0, 7) }}
        >
          <Form.Item name="project_id" label={t('projectLink.selectProject')}>
            <Select
              options={projectList.map((p) => ({ value: String(p.id), label: `${p.name} ${p.client?.name ? `(${clientLabel(p.client.short_name, p.client.name)})` : ''}` }))}
            />
          </Form.Item>
          <Form.Item name="month" label={t('projectLink.selectMonth')}>
            <Input type="month" />
          </Form.Item>
        </Form>
      </Modal>
    </Box>
  )
}
