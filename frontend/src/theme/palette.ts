// Theme C — Indigo Mist
const palette = {
  primary: {
    main: '#4F46E5',
    light: '#EDE9FE',
    dark: '#4338CA',
    text: '#4338CA',
    contrastText: '#FFFFFF',
  },
  secondary: {
    main: '#7C3AED',
    light: '#EDE9FE',
    dark: '#6D28D9',
    text: '#6D28D9',
    contrastText: '#FFFFFF',
  },
  // `main` is a fill colour and `dark` is a step on it; neither clears 4.5:1 as text on a white panel
  // (#10B981 is 2.9, #F59E0B 2.2). `text` is the shade the same meaning is written in.
  error: {
    main: '#EF4444',
    light: '#FEE2E2',
    dark: '#DC2626',
    text: '#B91C1C',
    contrastText: '#FFFFFF',
  },
  warning: {
    main: '#F59E0B',
    light: '#FEF3C7',
    dark: '#D97706',
    text: '#B45309',
    contrastText: '#000000',
  },
  success: {
    main: '#10B981',
    light: '#D1FAE5',
    dark: '#059669',
    text: '#047857',
    contrastText: '#FFFFFF',
  },
  info: {
    main: '#0EA5E9',
    light: '#E0F2FE',
    dark: '#0284C7',
    text: '#0369A1',
    contrastText: '#FFFFFF',
  },
  grey: {
    50: '#FAFAFA',
    100: '#F4F4F5',
    200: '#E4E4E7',
    300: '#D4D4D8',
    400: '#A1A1AA',
    500: '#71717A',
    600: '#52525B',
    700: '#3F3F46',
    800: '#27272A',
    900: '#18181B',
  },
  background: {
    default: '#F7F7F9',
    paper: '#FFFFFF',
  },
  text: {
    primary: '#18181B',
    secondary: '#71717A',
    disabled: '#A1A1AA',
  },
  divider: '#E4E4E7',
}

export default palette
