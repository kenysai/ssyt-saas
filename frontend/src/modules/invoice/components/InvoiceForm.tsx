import { useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Alert, Autocomplete, Box, Button, Checkbox, Dialog, DialogActions, DialogContent, DialogTitle, FormControl, FormControlLabel,
  Grid, IconButton, InputLabel, MenuItem, Select, Table, TableBody, TableCell, TableHead, TableRow, TextField, Typography,
} from '@mui/material'
import { Add as AddIcon, Delete as DeleteIcon, FolderOpen as ProjectImportIcon } from '@mui/icons-material'
import { useToast } from '@/components'
import { apiErrorMessage } from '@/utils/apiError'
import { CURRENCIES, MAX_INVOICE_ITEMS, downloadInvoicePdf, invoiceApi, type CreateInvoiceRequest, type Invoice, type InvoiceDetail } from '../api'
import { projectApi } from '@/modules/project/api'
import { allocationApi } from '@/modules/allocation/api'
import { useAuthStore } from '@/store/authStore'
import type { ItemDraft } from '../draft'
import { computeTotals, formatMoney, parseHundredths } from '../calc'
import { draftFromInvoice, filterParties, findParty, initialForm, newItem } from '../draft'

function SectionTitle({ children, first }: { children: string; first?: boolean }) {
  return (
    <Grid size={{ xs: 12 }}>
      <Typography variant="subtitle2" color="text.secondary" sx={{ borderBottom: 1, borderColor: 'divider', pb: 0.5, mt: first ? 0 : 1 }}>
        {children}
      </Typography>
    </Grid>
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
    return <Alert severity="info">{t(canManageSellers ? 'invoice.message.noSeller' : 'invoice.message.noSellerAsk')}</Alert>
  }

  return (
    <Box sx={{ maxWidth: 960 }}>
      {copyFrom && (
        <Alert severity={copyFrom.status === 'void' ? 'warning' : 'info'} sx={{ mb: 2 }}>
          {t(copyFrom.status === 'void' ? 'invoice.message.copyVoidHint' : 'invoice.message.copyHint', { no: copyFrom.invoice_no })}
          {sellerGone && ` ${t('invoice.message.copySellerGone')}`}
        </Alert>
      )}
      <Box sx={{ display: 'flex', justifyContent: 'flex-end', mb: 1.5 }}>
        <Button
          size="small"
          variant="outlined"
          startIcon={<ProjectImportIcon fontSize="small" />}
          onClick={() => setImportDialogOpen(true)}
        >
          {t('projectLink.importFromProject')}
        </Button>
      </Box>
      <Grid container spacing={2}>
        <SectionTitle first>{t('invoice.label.sectionBasic')}</SectionTitle>
        <Grid size={{ xs: 12, sm: 6 }}>
          <FormControl fullWidth required>
            <InputLabel>{t('invoice.field.seller')}</InputLabel>
            <Select
              value={form.sellerId}
              label={t('invoice.field.seller')}
              onChange={(e) => {
                const seller = sellers.find((s) => String(s.id) === e.target.value)
                set({ sellerId: e.target.value, suffix: seller?.invoice_suffix ?? form.suffix })
              }}
            >
              {sellers.map((s) => <MenuItem key={s.id} value={String(s.id)}>{s.name}</MenuItem>)}
            </Select>
          </FormControl>
        </Grid>
        <Grid size={{ xs: 6, sm: 3 }}>
          <TextField label={t('invoice.field.invoiceDate')} type="date" required fullWidth value={form.invoiceDate}
            onChange={(e) => set({ invoiceDate: e.target.value })} slotProps={{ inputLabel: { shrink: true } }} />
        </Grid>
        <Grid size={{ xs: 6, sm: 3 }}>
          <TextField label={t('invoice.field.suffix')} fullWidth value={form.suffix} placeholder={t('invoice.placeholder.suffix')}
            onChange={(e) => set({ suffix: e.target.value })} slotProps={{ htmlInput: { maxLength: 10 } }} />
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }}>
          <FormControl fullWidth>
            <InputLabel>{t('invoice.field.currency')}</InputLabel>
            <Select value={form.currency} label={t('invoice.field.currency')} onChange={(e) => set({ currency: e.target.value })}>
              {CURRENCIES.map((c) => <MenuItem key={c.code} value={c.code}>{c.code} ({c.symbol})</MenuItem>)}
            </Select>
          </FormControl>
        </Grid>

        <SectionTitle>{t('invoice.label.sectionCustomer')}</SectionTitle>
        {projectId !== null && !projectParty && (
          <Grid size={{ xs: 12 }}>
            <Alert severity="warning">{t('invoice.message.projectWithoutParty', { name: issuedForProject?.name ?? '' })}</Alert>
          </Grid>
        )}
        {projectParty && (
          <Grid size={{ xs: 12 }}>
            <Alert severity="info">{t('invoice.message.billToFromProject', { name: issuedForProject?.name ?? '', party: projectParty.name })}</Alert>
          </Grid>
        )}
        <Grid size={{ xs: 12, sm: 6 }}>
          {/* Typed freely or picked from the saved customers; a pick fills in the address too, and both stay editable.
              A project's entity is not editable here: it is one text shared by every project invoicing to it. */}
          <Autocomplete
            disabled={!!projectParty}
            freeSolo
            options={parties}
            filterOptions={(options, state) => filterParties(options, state.inputValue)}
            getOptionLabel={(o) => (typeof o === 'string' ? o : o.name)}
            getOptionKey={(o) => (typeof o === 'string' ? o : o.id)}
            inputValue={form.billName}
            onInputChange={(_, value, reason) => { if (reason === 'input' || reason === 'clear') set({ billName: value }) }}
            onChange={(_, value) => { if (value && typeof value !== 'string') set({ billName: value.name, billAddress: value.address }) }}
            renderOption={(props, p) => {
              const { key, ...rest } = props
              return (
                <li key={key} {...rest}>
                  <Box sx={{ minWidth: 0 }}>
                    <Typography variant="body2" noWrap>{p.name}{p.note ? ` · ${p.note}` : ''}</Typography>
                    <Typography variant="caption" color="text.secondary" noWrap component="div">{p.address.split('\n')[0]}</Typography>
                  </Box>
                </li>
              )
            }}
            renderInput={(params) => (
              <TextField {...params} label={`${t('invoice.label.billTo')} - ${t('invoice.field.name')}`} required placeholder={t('invoice.placeholder.billName')}
                slotProps={{ ...params.slotProps, htmlInput: { ...params.slotProps.htmlInput, maxLength: 255 } }} />
            )}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }}>
          <TextField label={`${t('invoice.label.billTo')} - ${t('invoice.field.address')}`} fullWidth multiline minRows={2} value={form.billAddress}
            placeholder={t('invoice.placeholder.billAddress')} slotProps={{ htmlInput: { readOnly: !!projectParty } }}
            onChange={(e) => set({ billAddress: e.target.value })} />
        </Grid>
        {form.billName.trim() !== '' && !findParty(parties, form.billName, form.billAddress) && (
          <Grid size={{ xs: 12 }}>
            <FormControlLabel
              control={<Checkbox checked={saveParty} onChange={(e) => setSaveParty(e.target.checked)} />}
              label={t('invoice.field.saveParty')}
            />
          </Grid>
        )}
        <Grid size={{ xs: 12 }}>
          <FormControlLabel
            control={<Checkbox checked={form.shipSame} onChange={(e) => set({ shipSame: e.target.checked })} />}
            label={t('invoice.field.shipSame')}
          />
        </Grid>
        {!form.shipSame && (
          <>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField label={`${t('invoice.label.shipTo')} - ${t('invoice.field.name')}`} fullWidth value={form.shipName}
                onChange={(e) => set({ shipName: e.target.value })} slotProps={{ htmlInput: { maxLength: 255 } }} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField label={`${t('invoice.label.shipTo')} - ${t('invoice.field.address')}`} fullWidth multiline minRows={2} value={form.shipAddress}
                onChange={(e) => set({ shipAddress: e.target.value })} />
            </Grid>
          </>
        )}

        <SectionTitle>{t('invoice.label.sectionOrder')}</SectionTitle>
        {([
          ['salesperson', 'salesperson'], ['poNumber', 'poNumber'], ['shipVia', 'shipVia'], ['fobPoint', 'fobPoint'], ['terms', 'terms'],
        ] as const).map(([key, label]) => (
          <Grid key={key} size={{ xs: 12, sm: 6, md: 4 }}>
            <TextField label={t(`invoice.field.${label}`)} fullWidth value={form[key]} onChange={(e) => set({ [key]: e.target.value })} />
          </Grid>
        ))}
        <Grid size={{ xs: 12, sm: 6, md: 4 }}>
          <TextField label={t('invoice.field.shipDate')} type="date" fullWidth value={form.shipDate}
            onChange={(e) => set({ shipDate: e.target.value })} slotProps={{ inputLabel: { shrink: true } }} />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <TextField label={t('invoice.field.comments')} fullWidth multiline minRows={2} value={form.comments} onChange={(e) => set({ comments: e.target.value })} />
        </Grid>

        <SectionTitle>{t('invoice.label.sectionItems')}</SectionTitle>
        <Grid size={{ xs: 12 }}>
          <Table size="small">
            <TableHead>
              <TableRow>
                <TableCell sx={{ width: 110 }}>{t('invoice.field.quantity')}</TableCell>
                <TableCell>{t('invoice.field.description')}</TableCell>
                <TableCell sx={{ width: 150 }}>{t('invoice.field.unitPrice')}</TableCell>
                <TableCell sx={{ width: 150 }} align="right">{t('invoice.field.amount')}</TableCell>
                <TableCell sx={{ width: 48 }} />
              </TableRow>
            </TableHead>
            <TableBody>
              {items.map((it, i) => (
                <TableRow key={i}>
                  <TableCell>
                    <TextField size="small" value={it.quantity} onChange={(e) => setItem(i, { quantity: e.target.value })}
                      slotProps={{ htmlInput: { 'aria-label': `${t('invoice.field.quantity')} ${i + 1}`, inputMode: 'decimal' } }} />
                  </TableCell>
                  <TableCell>
                    <TextField size="small" fullWidth multiline minRows={1} value={it.description} onChange={(e) => setItem(i, { description: e.target.value })}
                      slotProps={{ htmlInput: { 'aria-label': `${t('invoice.field.description')} ${i + 1}` } }} />
                  </TableCell>
                  <TableCell>
                    <TextField size="small" value={it.unit_price} onChange={(e) => setItem(i, { unit_price: e.target.value })}
                      slotProps={{ htmlInput: { 'aria-label': `${t('invoice.field.unitPrice')} ${i + 1}`, inputMode: 'decimal' } }} />
                  </TableCell>
                  <TableCell align="right">{totals.amounts[i] === null ? '-' : formatMoney(form.currency, totals.amounts[i]!)}</TableCell>
                  <TableCell>
                    {items.length > 1 && (
                      <IconButton size="small" aria-label={`${t('invoice.action.removeItem')} ${i + 1}`} onClick={() => setItems((list) => list.filter((_, n) => n !== i))}>
                        <DeleteIcon fontSize="small" />
                      </IconButton>
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
          <Button startIcon={<AddIcon />} sx={{ mt: 1 }} disabled={items.length >= MAX_INVOICE_ITEMS} onClick={() => setItems((list) => [...list, newItem()])}>
            {t('invoice.action.addItem')}
          </Button>
          {items.length >= MAX_INVOICE_ITEMS && (
            <Typography variant="caption" color="text.secondary" sx={{ ml: 1 }}>{t('invoice.message.maxItems', { max: MAX_INVOICE_ITEMS })}</Typography>
          )}
        </Grid>

        <SectionTitle>{t('invoice.label.sectionTotals')}</SectionTitle>
        <Grid size={{ xs: 6, sm: 3 }}>
          <TextField label={t('invoice.field.taxRate')} fullWidth value={form.taxRate} onChange={(e) => set({ taxRate: e.target.value })}
            slotProps={{ htmlInput: { inputMode: 'decimal' } }} />
        </Grid>
        <Grid size={{ xs: 6, sm: 3 }}>
          <TextField label={t('invoice.field.shipping')} fullWidth value={form.shipping} onChange={(e) => set({ shipping: e.target.value })}
            slotProps={{ htmlInput: { inputMode: 'decimal' } }} />
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }}>
          <Box sx={{ display: 'grid', gridTemplateColumns: '1fr auto', columnGap: 3, rowGap: 0.5, justifyContent: 'end' }}>
            <Typography color="text.secondary">{t('invoice.field.subtotal')}</Typography>
            <Typography align="right">{formatMoney(form.currency, totals.subtotal)}</Typography>
            <Typography color="text.secondary">{t('invoice.field.tax')}</Typography>
            <Typography align="right">{formatMoney(form.currency, totals.tax)}</Typography>
            <Typography color="text.secondary">{t('invoice.field.shipping')}</Typography>
            <Typography align="right">{formatMoney(form.currency, totals.shipping)}</Typography>
            <Typography sx={{ fontWeight: 700 }}>{t('invoice.field.total')}</Typography>
            <Typography sx={{ fontWeight: 700 }} align="right" data-testid="invoice-total">{formatMoney(form.currency, totals.total)}</Typography>
          </Box>
        </Grid>
      </Grid>

      <Box sx={{ mt: 3, display: 'flex', gap: 1 }}>
        <Button variant="contained" onClick={handleSubmit} disabled={createMutation.isPending}>{t('invoice.action.generate')}</Button>
      </Box>

      <Dialog open={!!issued} onClose={closeIssued}>
        <DialogTitle>{t('invoice.dialog.issuedTitle')}</DialogTitle>
        <DialogContent>
          {issued && <Typography>{t('invoice.dialog.issuedBody', { no: issued.invoice_no, total: formatMoney(issued.currency, Math.round(issued.total * 100)) })}</Typography>}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => issued && downloadInvoicePdf(issued.id, issued.invoice_no).catch(() => toast.error(t('invoice.toast.downloadFailed')))}>
            {t('invoice.action.download')}
          </Button>
          <Button variant="contained" onClick={closeIssued}>{t('invoice.action.close')}</Button>
        </DialogActions>
      </Dialog>

      <Dialog open={importDialogOpen} onClose={() => setImportDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('projectLink.importDialogTitle')}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <FormControl fullWidth size="small">
              <InputLabel>{t('projectLink.selectProject')}</InputLabel>
              <Select
                value={importProjectId}
                label={t('projectLink.selectProject')}
                onChange={(e) => setImportProjectId(e.target.value)}
              >
                {projectList.map((p) => (
                  <MenuItem key={p.id} value={String(p.id)}>
                    {p.name} {p.client?.name ? `(${p.client.name})` : ''}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
            <TextField
              label={t('projectLink.selectMonth')}
              type="month"
              size="small"
              fullWidth
              value={importMonth}
              onChange={(e) => setImportMonth(e.target.value)}
              slotProps={{ inputLabel: { shrink: true } }}
            />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setImportDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button
            variant="outlined"
            disabled={!selectedImportProject}
            onClick={() => applyProjectImport(false)}
          >
            {t('projectLink.importClientOnly')}
          </Button>
          <Button
            variant="contained"
            disabled={!selectedImportProject}
            onClick={() => applyProjectImport(true)}
          >
            {t('projectLink.importWithMembers', { count: activeImportMembers.length })}
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}
