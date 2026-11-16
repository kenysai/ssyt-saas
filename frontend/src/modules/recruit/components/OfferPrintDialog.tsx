import { useEffect, useState } from 'react'
import { Button, Modal } from 'antd'
import { CloseOutlined as CloseIcon, PrinterOutlined as PrintIcon } from '@ant-design/icons'
import { useTranslation } from 'react-i18next'
import { Box, sxClass } from '@/ui'
import type { OfferLetterData } from '../api'
import { OfferLetter } from './OfferLetter'

// While a letter is printed only the letter is: everything else on the page (the app, the toasts) is hidden, and
// the dialog stops being a fixed, scrolling box so a long letter runs over as many pages as it needs. The rules are
// compiled by the app's own `sx` (see ui/css.ts) and hung on the parts of antd's modal they speak about, so the
// dialog keeps antd's DOM.
const PRINT_WRAPPER = sxClass({ '@media print': { position: 'static', overflow: 'visible', height: 'auto' } })
const PRINT_PANEL = sxClass({ '@media print': { position: 'static', top: 0, maxWidth: 'none', margin: 0, paddingBottom: 0 } })
const PRINT_CONTAINER = sxClass({ '@media print': { borderRadius: 0, padding: 0, boxShadow: 'none', minHeight: 'auto' } })
const PRINT_MASK = sxClass({ '@media print': { display: 'none' } })

// antd renders a modal into a node of its own under <body>; the print view goes into a node of the page instead, so
// the rule below can name it and leave everything else off the paper.
const PRINT_ROOT = 'offer-print-root'

function usePrintRoot(): HTMLElement {
  const [host] = useState(() => {
    const el = document.createElement('div')
    el.className = PRINT_ROOT
    return el
  })
  useEffect(() => {
    document.body.appendChild(host)
    return () => { host.remove() }
  }, [host])
  return host
}

// A full-screen view of the letter that prints it ("Save as PDF" is the browser's print dialog). It closes itself
// once printing is done or cancelled.
export function OfferPrintDialog({ data, onClose }: { data: OfferLetterData; onClose: () => void }) {
  const { t } = useTranslation()
  const host = usePrintRoot()

  useEffect(() => {
    window.addEventListener('afterprint', onClose)
    return () => window.removeEventListener('afterprint', onClose)
  }, [onClose])

  return (
    <Modal
      open
      title={t('recruit.dialog.offer.printTitle')}
      getContainer={() => host}
      onCancel={onClose}
      closable={false}
      footer={null}
      width="100%"
      style={{ top: 0, maxWidth: '100%' }}
      className={PRINT_PANEL}
      classNames={{ wrapper: PRINT_WRAPPER, container: PRINT_CONTAINER, mask: PRINT_MASK, header: sxClass({ display: 'none' }) }}
      styles={{ wrapper: { padding: 0 }, container: { minHeight: '100vh', maxWidth: '100%', margin: 0, padding: 0, borderRadius: 0, boxShadow: 'none' }, body: { padding: 0 } }}
    >
      <Box sx={{ maxWidth: 720, mx: 'auto', px: { xs: 2, sm: 7 }, py: 5, width: '100%', '@media print': { py: 0, px: 0 } }}>
        <OfferLetter data={data} />
        {/* On paper only the letter is left: the buttons, and every other child of <body> (the application, the
            toasts), are hidden. `sx` compiles `&` to this element's own class, so the rule hides both. */}
        <Box
          sx={{
            mt: 4,
            pt: 3,
            borderTop: 1,
            borderColor: 'divider',
            display: 'flex',
            justifyContent: 'center',
            gap: 1.5,
            '@media print': { '&, body > *:not(.offer-print-root)': { display: 'none !important' } },
          }}
        >
          <Button icon={<CloseIcon aria-hidden />} onClick={onClose}>{t('common.action.close')}</Button>
          <Button type="primary" icon={<PrintIcon aria-hidden />} onClick={() => window.print()}>{t('recruit.action.offerPrint')}</Button>
        </Box>
      </Box>
    </Modal>
  )
}
