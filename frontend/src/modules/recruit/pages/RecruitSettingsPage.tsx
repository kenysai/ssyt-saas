import { useEffect, useRef, useState } from 'react'
import { Alert, Autocomplete, Box, Button, Card, CardContent, Chip, Collapse, TextField, Typography } from '@mui/material'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, useToast } from '@/components'
import { recruitSettingsApi, type RecruitSettings, type SettingKey } from '../api'
import { errorMessage } from '../utils'
import { ExamSettingsCard } from '../components/ExamSettingsCard'
import { LoadErrorAlert } from '../components/LoadErrorAlert'

const PARAMS: { key: SettingKey; type: 'model' | 'number'; step?: number; min?: number; max?: number }[] = [
  { key: 'ai_clean_model', type: 'model' },
  { key: 'ai_analyze_model', type: 'model' },
  { key: 'ai_clean_temperature', type: 'number', step: 0.05, min: 0, max: 1.5 },
  { key: 'ai_clean_max_tokens', type: 'number', step: 500, min: 1000, max: 16000 },
  { key: 'ai_analyze_master_temperature', type: 'number', step: 0.05, min: 0, max: 1.5 },
  { key: 'ai_analyze_master_max_tokens', type: 'number', step: 500, min: 1000, max: 16000 },
]
const PROMPTS: SettingKey[] = ['prompt_clean_master', 'prompt_analyze_master']
// The AI insight of the recruitment reports (weekly and monthly): its model, temperature, length and prompt.
const REPORT_PARAMS: typeof PARAMS = [
  { key: 'ai_report_model', type: 'model' },
  { key: 'ai_report_temperature', type: 'number', step: 0.05, min: 0, max: 1.5 },
  { key: 'ai_report_max_tokens', type: 'number', step: 100, min: 200, max: 2000 },
]

interface SettingsApi {
  // onRefused runs when the server did not take the value
  save: (key: SettingKey, value: string, onRefused?: () => void) => void
  reset: (key: SettingKey) => void
  busy: boolean
}

// One value that is saved when the field is left (and only when it changed), with a mark when an administrator has set it.
function ParamField({ def, data, api }: { def: (typeof PARAMS)[number]; data: RecruitSettings; api: SettingsApi }) {
  const { t } = useTranslation()
  const stored = data.values[def.key] ?? ''
  const [value, setValue] = useState(stored)
  // what the server has now (after a save, a reset, a refetch) is what the box shows
  useEffect(() => setValue(stored), [stored])
  const overridden = data.overridden.includes(def.key)
  const label = t(`recruit.intake.settings.label.${def.key}`)

  return (
    <Box data-testid={`param-${def.key}`}>
      {def.type === 'model' ? (
        <ModelInput settingKey={def.key} label={label} stored={stored} overridden={overridden} data={data} api={api} />
      ) : (
        <TextField
          fullWidth
          label={label}
          type={def.type}
          value={value}
          disabled={api.busy}
          onChange={(e) => setValue(e.target.value)}
          onBlur={() => value.trim() !== stored && api.save(def.key, value, () => setValue(stored))}
          onKeyDown={(e) => e.key === 'Enter' && (e.target as HTMLInputElement).blur()}
          slotProps={{ htmlInput: { step: def.step, min: def.min, max: def.max } }}
          helperText={t(`recruit.intake.settings.help.${def.key}`, { defaultValue: '' })}
        />
      )}
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mt: 0.5, minHeight: 24 }}>
        {overridden && <Chip size="small" color="primary" variant="outlined" label={t('recruit.intake.settings.customized')} />}
        {overridden && <Button size="small" onClick={() => api.reset(def.key)} disabled={api.busy}>{t('recruit.intake.settings.resetDefault')}</Button>}
        {!overridden && def.type !== 'model' && data.defaults[def.key] !== '' && <Typography variant="caption" color="text.secondary">{t('recruit.intake.settings.default', { value: data.defaults[def.key] })}</Typography>}
      </Box>
    </Box>
  )
}

// A model name: picked from what the AI gateway offers, or typed (the list may not load, and a model the gateway does not
// list can still be named). Choosing, pressing Enter or leaving the box saves; clearing it puts the default back, which is
// the environment's model. The list is read once and shared by every model box; a list that is loading or failed never
// blocks the box or the save.
function ModelInput({ settingKey, label, stored, overridden, data, api }: { settingKey: SettingKey; label: string; stored: string; overridden: boolean; data: RecruitSettings; api: SettingsApi }) {
  const { t } = useTranslation()
  const [text, setText] = useState(stored)
  useEffect(() => setText(stored), [stored])
  // the last value sent, so that choosing an option and then leaving the box do not save it twice
  const sent = useRef<string | null>(null)
  useEffect(() => { sent.current = null }, [stored])
  const { data: res, isLoading, isError, error } = useQuery({ queryKey: ['recruit-ai-models'], queryFn: recruitSettingsApi.models, staleTime: 5 * 60_000, retry: false })
  const options = res?.success === true && Array.isArray(res.data?.models) ? res.data.models.map((m) => m.id) : []
  const failed = isError || (res !== undefined && options.length === 0 && res.success !== true)

  const commit = (raw: string | null) => {
    const v = (raw ?? '').trim()
    if (v === stored || v === sent.current) return
    if (v === '') { if (overridden) api.reset(settingKey); return }
    sent.current = v
    api.save(settingKey, v, () => { sent.current = null; setText(stored) })
  }
  const fallback = data.env_model ? t('recruit.intake.settings.fallsBackTo', { model: data.env_model }) : t('recruit.intake.settings.fallsBackEnv')
  const hint = failed ? `${fallback} · ${errorMessage(t, error, t('recruit.intake.settings.modelsFailed'))}` : fallback

  return (
    <Autocomplete
      freeSolo
      fullWidth
      options={options}
      loading={isLoading}
      loadingText={t('recruit.intake.settings.modelsLoading')}
      noOptionsText={t('recruit.intake.settings.noModels')}
      value={stored || null}
      inputValue={text}
      disabled={api.busy}
      onInputChange={(_, v, reason) => { setText(v); if (reason === 'clear') commit('') }}
      onChange={(_, v) => commit(v)}
      onBlur={() => commit(text)}
      renderInput={(params) => <TextField {...params} label={label} helperText={hint} />}
    />
  )
}

// A prompt: collapsed it shows the first line and the length; opened it is edited in a monospace box and saved, or put
// back to the default (asked first: what was written is gone).
function PromptEditor({ settingKey, data, api, hint }: { settingKey: SettingKey; data: RecruitSettings; api: SettingsApi; hint?: string }) {
  const { t } = useTranslation()
  const stored = data.values[settingKey] ?? ''
  const [open, setOpen] = useState(false)
  const [draft, setDraft] = useState(stored)
  const [asking, setAsking] = useState(false)
  useEffect(() => setDraft(stored), [stored])
  const overridden = data.overridden.includes(settingKey)
  const dirty = draft !== stored
  const label = t(`recruit.intake.settings.label.${settingKey}`)

  return (
    <Box sx={{ border: 1, borderColor: 'divider', borderRadius: 1 }} data-testid={`prompt-${settingKey}`}>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, p: 1.5 }}>
        <Typography variant="subtitle2" sx={{ flex: 1 }}>{label}</Typography>
        {overridden && <Chip size="small" color="primary" variant="outlined" label={t('recruit.intake.settings.customized')} />}
        <Typography variant="caption" color="text.secondary">{t('recruit.intake.settings.chars', { count: stored.length })}</Typography>
        <Button size="small" aria-expanded={open} onClick={() => setOpen((v) => !v)}>{t(open ? 'recruit.intake.settings.collapse' : 'recruit.intake.settings.edit')}</Button>
      </Box>
      <Collapse in={open} unmountOnExit>
        <Box sx={{ p: 1.5, pt: 0 }}>
          <TextField
            fullWidth
            multiline
            minRows={12}
            maxRows={24}
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            slotProps={{ htmlInput: { 'aria-label': label, style: { fontFamily: 'monospace', fontSize: 12 } } }}
            helperText={`${t('recruit.intake.settings.chars', { count: draft.length })} · ${hint ?? t('recruit.intake.settings.promptHint')}`}
          />
          <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 1, mt: 1 }}>
            <Button size="small" disabled={!overridden || api.busy} onClick={() => setAsking(true)}>{t('recruit.intake.settings.resetDefault')}</Button>
            <Button size="small" disabled={!dirty || api.busy} onClick={() => setDraft(stored)}>{t('common.action.cancel')}</Button>
            <Button size="small" variant="contained" disabled={!dirty || api.busy} onClick={() => api.save(settingKey, draft)}>{t('common.action.save')}</Button>
          </Box>
        </Box>
      </Collapse>
      <ConfirmDialog
        open={asking}
        title={t('recruit.intake.settings.resetTitle')}
        message={t('recruit.intake.settings.resetConfirm', { key: label })}
        confirmText={t('recruit.intake.settings.resetDefault')}
        confirmColor="error"
        onConfirm={() => { setAsking(false); api.reset(settingKey) }}
        onCancel={() => setAsking(false)}
      />
    </Box>
  )
}

// The settings of the resume AI: the models, temperatures and token limits of the two masters, their prompts and the
// optional vision model for scanned resumes. The API key and the address of the AI service are not here: they are in the
// server's environment.
export function RecruitSettingsPage() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const { data: res, isError, isLoading } = useQuery({ queryKey: ['recruit-settings'], queryFn: recruitSettingsApi.get })
  const data = res?.success === true && res.data?.values ? res.data : undefined

  const apply = (next: { data: RecruitSettings }) => queryClient.setQueryData(['recruit-settings'], { success: true, data: next.data })
  const save = useMutation({
    mutationFn: (v: { key: SettingKey; value: string }) => recruitSettingsApi.set(v.key, v.value),
    onSuccess: (r) => { apply(r); toast.success(t('recruit.intake.settings.saved')) },
    // A refused value: the box goes back to what is stored (the query is read again) and the reason is told.
    onError: (err) => { toast.error(errorMessage(t, err, t('recruit.intake.settings.saveFailed'))); queryClient.invalidateQueries({ queryKey: ['recruit-settings'] }) },
  })
  const reset = useMutation({
    mutationFn: (key: SettingKey) => recruitSettingsApi.reset(key),
    onSuccess: (r) => { apply(r); toast.success(t('recruit.intake.settings.resetDone')) },
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.intake.settings.resetFailed'))),
  })
  const api: SettingsApi = { save: (key, value, onRefused) => save.mutate({ key, value }, { onError: onRefused }), reset: (key) => reset.mutate(key), busy: save.isPending || reset.isPending }

  return (
    <Box sx={{ height: '100%', overflow: 'auto' }}>
      <Box sx={{ maxWidth: 960, mx: 'auto', display: 'flex', flexDirection: 'column', gap: 2 }}>
        {(isError || (res && !data)) && <LoadErrorAlert onRetry={() => queryClient.invalidateQueries({ queryKey: ['recruit-settings'] })} />}
        {isLoading && <Typography color="text.secondary">{t('common.message.loading')}</Typography>}
        {data && (
          <>
            {!data.ai_configured && <Alert severity="warning">{t('recruit.intake.settings.notConfigured')}</Alert>}
            <Card variant="outlined">
              <CardContent sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
                <Typography variant="h6">{t('recruit.intake.settings.masters')}</Typography>
                <Typography variant="body2" color="text.secondary">{t('recruit.intake.settings.mastersHint')}</Typography>
                <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: '1fr 1fr' }, gap: 2 }}>
                  {PARAMS.map((p) => <ParamField key={p.key} def={p} data={data} api={api} />)}
                </Box>
                {PROMPTS.map((k) => <PromptEditor key={k} settingKey={k} data={data} api={api} />)}
              </CardContent>
            </Card>
            <Card variant="outlined">
              <CardContent sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
                <Typography variant="h6">{t('recruit.intake.settings.vision')}</Typography>
                <Typography variant="body2" color="text.secondary">{t('recruit.intake.settings.visionHint')}</Typography>
                <Box sx={{ maxWidth: 480 }}>
                  <ParamField def={{ key: 'ai_vision_model', type: 'model' }} data={data} api={api} />
                </Box>
                {!data.values.ai_vision_model && !data.env_model && <Alert severity="info">{t('recruit.intake.settings.visionOff')}</Alert>}
              </CardContent>
            </Card>
            <Card variant="outlined">
              <CardContent sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
                <Typography variant="h6">{t('recruitReport.label.settingsTitle')}</Typography>
                <Typography variant="body2" color="text.secondary">{t('recruitReport.label.settingsHint')}</Typography>
                <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: '1fr 1fr' }, gap: 2 }}>
                  {REPORT_PARAMS.map((p) => <ParamField key={p.key} def={p} data={data} api={api} />)}
                </Box>
                <PromptEditor settingKey="prompt_report_summary" data={data} api={api} hint={t('recruitReport.label.settingsPromptHint')} />
              </CardContent>
            </Card>
          </>
        )}
        <ExamSettingsCard />
      </Box>
    </Box>
  )
}
