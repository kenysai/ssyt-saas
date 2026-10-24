import { Box } from '@mui/material'
import logoColor from '@/assets/logo-color.png'

// The company logo for the pages with a light background (sign-in, pages opened from a link).
//
// The wordmark is the heavy part of the logo and sits right of its middle (the mark is a small piece on the left), so
// centring the picture puts the wordmark off the axis of what is under it. Moving the picture left by a share of its
// own width, which keeps holding when the logo is made bigger or smaller, puts the wordmark on the axis.
const SHIFT = '-13%'

export function BrandLogo({ height }: { height: number }) {
  return <Box component="img" src={logoColor} alt="盛世云图" sx={{ height, width: 'auto', transform: `translateX(${SHIFT})` }} />
}
