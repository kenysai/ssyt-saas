import { useEffect } from 'react'
import { Box, Button, Dialog, GlobalStyles } from '@mui/material'
import { Close as CloseIcon, Print as PrintIcon } from '@mui/icons-material'
import { useTranslation } from 'react-i18next'
import type { OfferLetterData } from '../api'
import { OfferLetter } from './OfferLetter'

// While a letter is printed only the letter is: everything else on the page (the app, the toasts) is hidden, and
// the dialog stops being a fixed, scrolling box so a long letter runs over as many pages as it needs.
const PRINT_STYLES = {
  '@media print': {
    'body > *:not(.offer-print-root)': { display: 'none !important' },
    '.offer-print-root, .offer-print-root .MuiDialog-container, .offer-print-root .MuiDialog-paper': {
      position: 'static !important', overflow: 'visible !important', height: 'auto !important', maxHeight: 'none !important', boxShadow: 'none !important',
    },
    '.offer-print-root .MuiBackdrop-root': { display: 'none !important' },
    '.no-print': { display: 'none !important' },
  },
}

// A full-screen view of the letter that prints it ("Save as PDF" is the browser's print dialog). It closes itself
// once printing is done or cancelled.
export function OfferPrintDialog({ data, onClose }: { data: OfferLetterData; onClose: () => void }) {
  const { t } = useTranslation()

  useEffect(() => {
    window.addEventListener('afterprint', onClose)
    return () => window.removeEventListener('afterprint', onClose)
  }, [onClose])

  return (
    <Dialog open fullScreen onClose={onClose} className="offer-print-root" aria-label={t('recruit.dialog.offer.printTitle')}>
      <GlobalStyles styles={PRINT_STYLES} />
      <Box sx={{ maxWidth: 720, mx: 'auto', px: { xs: 2, sm: 7 }, py: 5, width: '100%' }}>
        <OfferLetter data={data} />
        <Box className="no-print" sx={{ mt: 4, pt: 3, borderTop: 1, borderColor: 'divider', display: 'flex', justifyContent: 'center', gap: 1.5 }}>
          <Button startIcon={<CloseIcon />} onClick={onClose}>{t('common.action.close')}</Button>
          <Button variant="contained" startIcon={<PrintIcon />} onClick={() => window.print()}>{t('recruit.action.offerPrint')}</Button>
        </Box>
      </Box>
    </Dialog>
  )
}
