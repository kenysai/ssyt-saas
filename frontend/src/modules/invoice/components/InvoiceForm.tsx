import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, AutoComplete, Button, Checkbox, Input, Modal, Select } from 'antd'
import { DeleteOutlined as DeleteIcon, FolderOpenOutlined as ProjectImportIcon, PlusOutlined as AddIcon } from '@ant-design/icons'
import { Box, Field, Table, Td, Text, Th, type Sx } from '@/ui'
import { InfoHint, useToast } from '@/components'
import { apiErrorMessage } from '@/utils/apiError'
import { CURRENCIES, MAX_INVOICE_ITEMS, downloadInvoicePdf, invoiceApi, type CreateInvoiceRequest, type Invoice, type InvoiceDetail } from '../api'
import { projectApi } from '@/modules/project/api'
import { allocationApi } from '@/modules/allocation/api'
import { useAuthStore } from '@/store/authStore'
import type { ItemDraft } from '../draft'
import { computeTotals, formatMoney, parseHundredths } from '../calc'
import { draftFromInvoice, filterParties, findParty, initialForm, newItem } from '../draft'

// MUI's 12-column grid as plain CSS: two and three fields to a row from `sm` and `md` up, one below.
const GRID: Sx = { display: 'grid', gridTemplateColumns: 'repeat(12, minmax(0, 1fr))', columnGap: 2, rowGap: 2 }
const FULL: Sx = { gridColumn: '1 / -1' }
const HALF: Sx = { gridColumn: { xs: '1 / -1', sm: 'span 6' } }
const QUARTER: Sx = { gridColumn: { xs: 'span 6', sm: 'span 3' } }
const THIRD: Sx = { gridColumn: { xs: '1 / -1', sm: 'span 6', md: 'span 4' } }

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

// copyFrom: an issued invoice this one starts from (see draftFromInvoice); the parent remounts the form for each copy.
export function InvoiceForm({ copyFrom }: { copyFrom?: InvoiceDetail }) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const canManageSellers = useAuthStore((s) => s.hasPermission('invoice:manage-sellers'))
  const [start] = useState(() => (copyFrom ? draftFromInvoice(copyFrom, copyFrom.seller_id !== null ? [copyFrom.seller_id] : []) : null))
  const [form, setForm] = useState(() => start?.form ?? initialForm())
  const [items, setItems] = useState<ItemDraft[]>(() => start?.items ?? [newItem()])
  const [issued, setIssued] = useState<Invoice | null>(null)
  const [sellerGone, setSellerGone] = useState(false)
  const [saveParty, setSaveParty] = useState(true)
  const [searchParams, setSearchParams] = useSearchParams()
  const urlProjectId = Number(searchParams.get('project_id')) || null
  const [importDialogOpen, setImportDialogOpen] = useState(false)
  const [importProjectId, setImportProjectId] = useState<string>('')
  const [importMonth, setImportMonth] = useState(() => new Date().toISOString().slice(0, 7))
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
      filterParties(parties, form.billName).map((p) => ({
        value: p.name,
        title: p.name,
        label: (
          <Box sx={{ minWidth: 0 }}>
            <Text variant="body2" noWrap>{p.name}{p.note ? ` · ${p.note}` : ''}</Text>
            <Text variant="caption" color="text.secondary" noWrap component="div">{p.address.split('\n')[0]}</Text>
          </Box>
        ),
      })),
    [parties, form.billName],
  )

  // A project's entity fills the Bill To and stays read-only: the entity is one text, shared by every project that
  // invoices to it, so it is changed in the project (or the invoicing tool), not here.
  useEffect(() => {
    if (!projectParty || form.billName.trim() !== '') return
    setForm((f) => ({ ...f, billName: projectParty.name, billAddress: projectParty.address }))
  }, [projectParty, form.billName])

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
    setImportProjectId(String(urlProjectId))
    setImportDialogOpen(true)
    setSearchParams({}, { replace: true })
  }, [urlProjectId, setSearchParams])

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
      billAddress: matchedParty?.address || fallbackAddress || form.billAddress,
      poNumber: selectedImportProject.code || form.poNumber,
      salesperson: selectedImportProject.owner?.name || form.salesperson,
    })
    if (includeMembers && activeImportMembers.length > 0) {
      const nextItems: ItemDraft[] = activeImportMembers.slice(0, MAX_INVOICE_ITEMS).map((m) => ({
        quantity: String(Number((m.allocation_pct / 100).toFixed(2)) || 1),
        description: t('projectLink.memberItemTemplate', {
          project: selectedImportProject.name,
          name: m.employee?.name || `#${m.employee_id}`,
          role: m.role || m.project_level || '-',
          pct: m.allocation_pct,
          month: importMonth,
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
    if (sellers.length === 0 || sellers.some((s) => String(s.id) === form.sellerId)) return
    if (form.sellerId) setSellerGone(true)
    setForm((f) => ({ ...f, sellerId: String(sellers[0].id), suffix: f.suffix || sellers[0].invoice_suffix }))
  }, [sellers, form.sellerId])

  const set = (patch: Partial<typeof form>) => setForm((f) => ({ ...f, ...patch }))
  const setItem = (i: number, patch: Partial<ItemDraft>) => setItems((list) => list.map((it, n) => (n === i ? { ...it, ...patch } : it)))

  const totals = useMemo(() => computeTotals(items, form.taxRate, form.shipping), [items, form.taxRate, form.shipping])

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

  const handleSubmit = () => {
    if (!form.sellerId || !form.billName.trim()) {
      toast.error(t('common.toast.requiredFields'))
      return
    }
    const itemsOk = items.every((it) => {
      const qty = parseHundredths(it.quantity)
      return it.description.trim() !== '' && qty !== null && qty > 0 && parseHundredths(it.unit_price) !== null
    })
    if (!itemsOk) {
      toast.error(t('invoice.message.invalidItems'))
      return
    }
    for (const [field, value] of [[t('invoice.field.taxRate'), form.taxRate], [t('invoice.field.shipping'), form.shipping]]) {
      if (parseHundredths(value) === null) {
        toast.error(t('invoice.message.invalidNumber', { field }))
        return
      }
    }
    createMutation.mutate({
      seller_id: Number(form.sellerId),
      invoice_date: form.invoiceDate,
      invoice_suffix: form.suffix.trim() || undefined,
      currency: form.currency,
      bill_to: { name: form.billName, address: form.billAddress },
      ship_to: form.shipSame ? undefined : { name: form.shipName, address: form.shipAddress },
      comments: form.comments || undefined,
      salesperson: form.salesperson || undefined,
      po_number: form.poNumber || undefined,
      ship_date: form.shipDate || undefined,
      ship_via: form.shipVia || undefined,
      fob_point: form.fobPoint || undefined,
      terms: form.terms || undefined,
      items: items.map((it) => ({ quantity: Number(it.quantity), description: it.description, unit_price: Number(it.unit_price) })),
      tax_rate: Number(form.taxRate),
      shipping: Number(form.shipping),
      save_party: saveParty,
      project_id: projectId ?? undefined,
    })
  }

  const closeIssued = () => {
    setIssued(null)
    setProjectId(null)
    setImportProjectId('')
    // The next invoice starts clean but keeps the seller, currency and date.
    setForm((f) => ({ ...initialForm(), sellerId: f.sellerId, suffix: f.suffix, currency: f.currency, invoiceDate: f.invoiceDate }))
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
      <Box sx={GRID}>
        <SectionTitle first>{t('invoice.label.sectionBasic')}</SectionTitle>
        <Box sx={HALF}>
          <Field label={t('invoice.field.seller')} required>
            <Select
              value={form.sellerId}
              onChange={(value: string) => {
                const seller = sellers.find((s) => String(s.id) === value)
                set({ sellerId: value, suffix: seller?.invoice_suffix ?? form.suffix })
              }}
              options={sellers.map((s) => ({ value: String(s.id), label: s.name }))}
            />
          </Field>
        </Box>
        <Box sx={QUARTER}>
          <Field label={t('invoice.field.invoiceDate')} required>
            <Input type="date" value={form.invoiceDate} onChange={(e) => set({ invoiceDate: e.target.value })} />
          </Field>
        </Box>
        <Box sx={QUARTER}>
          <Field label={t('invoice.field.suffix')}>
            <Input maxLength={10} value={form.suffix} placeholder={t('invoice.placeholder.suffix')}
              onChange={(e) => set({ suffix: e.target.value })} />
          </Field>
        </Box>
        <Box sx={HALF}>
          <Field label={t('invoice.field.currency')}>
            <Select
              value={form.currency}
              onChange={(value: string) => set({ currency: value })}
              options={CURRENCIES.map((c) => ({ value: c.code, label: `${c.code} (${c.symbol})` }))}
            />
          </Field>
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
          <Field label={`${t('invoice.label.billTo')} - ${t('invoice.field.name')}`} required>
            <AutoComplete
              disabled={!!projectParty}
              value={form.billName}
              options={billNameOptions}
              placeholder={t('invoice.placeholder.billName')}
              onChange={(value: string) => set({ billName: String(value ?? '') })}
              onSelect={(value: string) => {
                const picked = parties.find((p) => p.name === value)
                if (picked) set({ billName: picked.name, billAddress: picked.address })
              }}
            />
          </Field>
        </Box>
        <Box sx={HALF}>
          <Field label={`${t('invoice.label.billTo')} - ${t('invoice.field.address')}`}>
            <Input.TextArea autoSize={{ minRows: 2 }} value={form.billAddress} readOnly={!!projectParty}
              placeholder={t('invoice.placeholder.billAddress')} onChange={(e) => set({ billAddress: e.target.value })} />
          </Field>
        </Box>
        {form.billName.trim() !== '' && !findParty(parties, form.billName, form.billAddress) && (
          <Box sx={FULL}>
            <Checkbox checked={saveParty} onChange={(e) => setSaveParty(e.target.checked)}>
              {t('invoice.field.saveParty')}
            </Checkbox>
          </Box>
        )}
        <Box sx={FULL}>
          <Checkbox checked={form.shipSame} onChange={(e) => set({ shipSame: e.target.checked })}>
            {t('invoice.field.shipSame')}
          </Checkbox>
        </Box>
        {!form.shipSame && (
          <>
            <Box sx={HALF}>
              <Field label={`${t('invoice.label.shipTo')} - ${t('invoice.field.name')}`}>
                <Input value={form.shipName} maxLength={255} onChange={(e) => set({ shipName: e.target.value })} />
              </Field>
            </Box>
            <Box sx={HALF}>
              <Field label={`${t('invoice.label.shipTo')} - ${t('invoice.field.address')}`}>
                <Input.TextArea autoSize={{ minRows: 2 }} value={form.shipAddress}
                  onChange={(e) => set({ shipAddress: e.target.value })} />
              </Field>
            </Box>
          </>
        )}

        <SectionTitle>{t('invoice.label.sectionOrder')}</SectionTitle>
        {([
          ['salesperson', 'salesperson'], ['poNumber', 'poNumber'], ['shipVia', 'shipVia'], ['fobPoint', 'fobPoint'], ['terms', 'terms'],
        ] as const).map(([key, label]) => (
          <Box key={key} sx={THIRD}>
            <Field label={t(`invoice.field.${label}`)}>
              <Input value={form[key]} onChange={(e) => set({ [key]: e.target.value })} />
            </Field>
          </Box>
        ))}
        <Box sx={THIRD}>
          <Field label={t('invoice.field.shipDate')}>
            <Input type="date" value={form.shipDate} onChange={(e) => set({ shipDate: e.target.value })} />
          </Field>
        </Box>
        <Box sx={FULL}>
          <Field label={t('invoice.field.comments')}>
            <Input.TextArea autoSize={{ minRows: 2 }} value={form.comments} onChange={(e) => set({ comments: e.target.value })} />
          </Field>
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
                  <Td align="right">{totals.amounts[i] === null ? '-' : formatMoney(form.currency, totals.amounts[i]!)}</Td>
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
          <Field label={t('invoice.field.taxRate')}>
            <Input value={form.taxRate} inputMode="decimal" onChange={(e) => set({ taxRate: e.target.value })} />
          </Field>
        </Box>
        <Box sx={QUARTER}>
          <Field label={t('invoice.field.shipping')}>
            <Input value={form.shipping} inputMode="decimal" onChange={(e) => set({ shipping: e.target.value })} />
          </Field>
        </Box>
        <Box sx={HALF}>
          <Box sx={{ display: 'grid', gridTemplateColumns: '1fr auto', columnGap: 3, rowGap: 0.5, justifyContent: 'end' }}>
            <Text color="text.secondary">{t('invoice.field.subtotal')}</Text>
            <Text align="right">{formatMoney(form.currency, totals.subtotal)}</Text>
            <Text color="text.secondary">{t('invoice.field.tax')}</Text>
            <Text align="right">{formatMoney(form.currency, totals.tax)}</Text>
            <Text color="text.secondary">{t('invoice.field.shipping')}</Text>
            <Text align="right">{formatMoney(form.currency, totals.shipping)}</Text>
            <Text sx={{ fontWeight: 700 }}>{t('invoice.field.total')}</Text>
            <Text sx={{ fontWeight: 700 }} align="right" data-testid="invoice-total">{formatMoney(form.currency, totals.total)}</Text>
          </Box>
        </Box>
      </Box>

      <Box sx={{ mt: 3, display: 'flex', gap: 1 }}>
        <Button type="primary" onClick={handleSubmit} disabled={createMutation.isPending}>{t('invoice.action.generate')}</Button>
      </Box>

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
          <Button key="client" disabled={!selectedImportProject} onClick={() => applyProjectImport(false)}>
            {t('projectLink.importClientOnly')}
          </Button>,
          <Button key="members" type="primary" disabled={!selectedImportProject} onClick={() => applyProjectImport(true)}>
            {t('projectLink.importWithMembers', { count: activeImportMembers.length })}
          </Button>,
        ]}
      >
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Field label={t('projectLink.selectProject')}>
            <Select
              value={importProjectId}
              onChange={(value: string) => setImportProjectId(value)}
              options={projectList.map((p) => ({ value: String(p.id), label: `${p.name} ${p.client?.name ? `(${p.client.name})` : ''}` }))}
            />
          </Field>
          <Field label={t('projectLink.selectMonth')}>
            <Input type="month" value={importMonth} onChange={(e) => setImportMonth(e.target.value)} />
          </Field>
        </Box>
      </Modal>
    </Box>
  )
}
