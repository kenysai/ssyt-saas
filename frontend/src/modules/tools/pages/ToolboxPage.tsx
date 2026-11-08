import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router-dom'
import { Button } from 'antd'
import { useAuthStore } from '@/store/authStore'
import { Box, Text } from '@/ui'
import { tools } from '../registry'

export function ToolboxPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  // hasPermission is called inside the selector so the list updates once permissions load
  const visible = useAuthStore((s) => tools.filter((tool) => s.hasPermission(tool.permission)))

  return (
    <Box>
      {visible.length === 0 ? (
        <Text color="text.secondary">{t('tools.message.empty')}</Text>
      ) : (
        <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr', md: '1fr 1fr 1fr' }, gap: 2 }}>
          {visible.map((tool) => (
            <Box
              key={tool.id}
              sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, bgcolor: 'background.paper', overflow: 'hidden' }}
            >
              <Button
                type="text"
                block
                aria-label={t(tool.titleKey)}
                onClick={() => navigate(tool.path)}
                style={{ height: 'auto', padding: 16, textAlign: 'left', whiteSpace: 'normal' }}
              >
                <Box sx={{ display: 'flex', gap: 2, alignItems: 'flex-start', width: '100%' }}>
                  <Box sx={{ color: 'primary.main', pt: 0.5 }}>{tool.icon}</Box>
                  <Box>
                    <Text variant="subtitle1" sx={{ fontWeight: 600, whiteSpace: 'normal' }}>{t(tool.titleKey)}</Text>
                    <Text variant="body2" color="text.secondary" sx={{ whiteSpace: 'normal' }}>{t(tool.descriptionKey)}</Text>
                  </Box>
                </Box>
              </Button>
            </Box>
          ))}
        </Box>
      )}
    </Box>
  )
}
