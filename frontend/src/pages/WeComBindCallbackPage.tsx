import { useEffect, useRef } from 'react'
import { Box, CircularProgress, Typography } from '@mui/material'
import { useTranslation } from 'react-i18next'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { meApi } from '@/modules/user/api'
import { useToast } from '@/components/useToast'
import { apiErrorMessage, envelopeErrorMessage } from '@/utils/apiError'

export function WeComBindCallbackPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [searchParams] = useSearchParams()
  const handled = useRef(false)

  const { mutate: bindWecom } = useMutation({
    mutationFn: (code: string) => meApi.bindWecom(code),
    onSuccess: (resp) => {
      if (resp.success) {
        queryClient.invalidateQueries({ queryKey: ['me', 'profile'] })
        toast.success(t('settings.wecomBind.bindSuccess'))
      } else {
        toast.error(envelopeErrorMessage(resp, t('settings.wecomBind.bindFailed')))
      }
      navigate('/settings', { replace: true })
    },
    onError: (err: unknown) => {
      toast.error(apiErrorMessage(err, t('settings.wecomBind.bindFailed')))
      navigate('/settings', { replace: true })
    },
  })

  useEffect(() => {
    if (handled.current) return
    handled.current = true

    const code = searchParams.get('code')
    if (!code) {
      toast.error(t('settings.wecomBind.bindFailed'))
      navigate('/settings', { replace: true })
      return
    }
    bindWecom(code)
  }, [searchParams, navigate, t, toast, bindWecom])

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', height: '100%', py: 8 }}>
      <CircularProgress />
      <Typography variant="body2" sx={{ mt: 2 }} color="text.secondary">
        {t('settings.wecomBind.binding')}
      </Typography>
    </Box>
  )
}
