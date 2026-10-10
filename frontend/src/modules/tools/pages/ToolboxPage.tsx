import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router-dom'
import { Box, Card, CardActionArea, CardContent, Grid, Typography } from '@mui/material'
import { useAuthStore } from '@/store/authStore'
import { tools } from '../registry'

export function ToolboxPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  // hasPermission is called inside the selector so the list updates once permissions load
  const visible = useAuthStore((s) => tools.filter((tool) => s.hasPermission(tool.permission)))

  return (
    <Box sx={{ p: 1 }}>
      {visible.length === 0 ? (
        <Typography color="text.secondary">{t('tools.message.empty')}</Typography>
      ) : (
        <Grid container spacing={2}>
          {visible.map((tool) => (
            <Grid key={tool.id} size={{ xs: 12, sm: 6, md: 4 }}>
              <Card variant="outlined">
                <CardActionArea onClick={() => navigate(tool.path)} aria-label={t(tool.titleKey)}>
                  <CardContent sx={{ display: 'flex', gap: 2, alignItems: 'flex-start' }}>
                    <Box sx={{ color: 'primary.main', pt: 0.5 }}>{tool.icon}</Box>
                    <Box>
                      <Typography variant="subtitle1" sx={{ fontWeight: 600 }}>{t(tool.titleKey)}</Typography>
                      <Typography variant="body2" color="text.secondary">{t(tool.descriptionKey)}</Typography>
                    </Box>
                  </CardContent>
                </CardActionArea>
              </Card>
            </Grid>
          ))}
        </Grid>
      )}
    </Box>
  )
}
