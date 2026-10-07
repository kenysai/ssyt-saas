import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'
import path from 'path'
import type { Plugin } from 'vite'

// Defaults are the local dev stack; the E2E suite overrides them via env
// (VITE_DEV_PORT / VITE_PROXY_TARGET).
const devPort = Number(process.env.VITE_DEV_PORT) || 35173
const apiTarget = process.env.VITE_PROXY_TARGET || 'http://localhost:38010'

// Vitest only: rewrite barrel imports from '@mui/icons-material' to per-icon paths,
// otherwise loading the ~10k-module barrel takes over a minute per test run.
const iconPathImports: Plugin = {
  name: 'test-icons-path-imports',
  enforce: 'pre',
  transform(code, id) {
    if (!/\.tsx?$/.test(id) || id.includes('node_modules')) return null
    const re = /import\s*\{([^}]+)\}\s*from\s*'@mui\/icons-material'/g
    if (!re.test(code)) return null
    re.lastIndex = 0
    return code.replace(re, (_m, names: string) =>
      names
        .split(',')
        .map((n) => n.trim())
        .filter(Boolean)
        .map((n) => {
          const [name, alias] = n.split(/\s+as\s+/)
          return `import ${alias ?? name} from '@mui/icons-material/${name}'`
        })
        .join('\n'),
    )
  },
}

export default defineConfig({
  plugins: [react(), ...(process.env.VITEST ? [iconPathImports] : [])],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  test: {
    environment: 'jsdom',
    globals: false,
    setupFiles: ['src/test/setup.ts'],
    include: ['src/**/*.test.{ts,tsx}'],
    css: false,
  },
  server: {
    port: devPort,
    strictPort: true,
    host: true,
    allowedHosts: true,
    proxy: {
      '/api/reports': {
        target: 'http://localhost:38020',
        changeOrigin: true,
        rewrite: (path) => path.replace(/^\/api/, ''),
      },
      '/api': {
        target: apiTarget,
        changeOrigin: true,
      },
    },
  },
})
