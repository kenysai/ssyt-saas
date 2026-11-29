import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'
import path from 'path'

// Defaults are the local dev stack; the E2E suite overrides them via env
// (VITE_DEV_PORT / VITE_PROXY_TARGET, and VITE_CACHE_DIR for a test slot other than 0).
const devPort = Number(process.env.VITE_DEV_PORT) || 35173
const apiTarget = process.env.VITE_PROXY_TARGET || 'http://localhost:38010'

export default defineConfig({
  cacheDir: process.env.VITE_CACHE_DIR || 'node_modules/.vite',
  // The favicons. Not `public`: the app has routes under /public/ (offer, exam, interview feedback), and Vite warns about
  // every request to a /public/ address when a directory of that name exists.
  publicDir: 'static',
  plugins: [react()],
  resolve: {
    alias: {
      '@': path.resolve(import.meta.dirname, './src'),
    },
  },
  build: {
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (!id.includes('node_modules')) return
          if (id.includes('/xlsx/')) return 'spreadsheet'
          // antd charts are G2 underneath: one chunk, kept off the dashboard's own
          if (id.includes('/@antv/') || id.includes('/@ant-design/charts') || id.includes('/@ant-design/plots')) return 'charts'
          // antd 6 ships its runtime as antd + @rc-component/* (and a few legacy rc-*).
          // One chunk keeps ConfigProvider/theme tokens with the components that read them.
          if (id.includes('/antd/') || id.includes('/@ant-design/') || id.includes('/@rc-component/') || /\/rc-[a-z-]+\//.test(id)) return 'antd'
          if (/\/(react|react-dom|scheduler)\//.test(id)) return 'react'
        },
      },
    },
  },
  test: {
    // Shared CI hosts have less memory than their reported CPU count suggests.
    maxWorkers: process.env.CI ? 2 : undefined,
    environment: 'jsdom',
    globals: false,
    setupFiles: ['src/test/setup.ts'],
    include: ['src/**/*.test.{ts,tsx}'],
    css: false,
    testTimeout: 20000, // heavy dialog tests pass in 2-3s alone but exceed 5s when the gate runs on a loaded machine
    // antd's rc-* runtime returns the literal id "test-id" whenever NODE_ENV is "test", so a second Modal (its
    // aria-labelledby) or Select (its aria-controls) collides with the first and dialogs lose their accessible name.
    // React's own development build is what "test" already selects, so "development" changes nothing else.
    env: { NODE_ENV: 'development' },
  },
  preview: {
    port: devPort,
    strictPort: true,
    host: '127.0.0.1',
    proxy: { '/api': { target: apiTarget, changeOrigin: true } },
  },
  server: {
    port: devPort,
    strictPort: true,
    host: '127.0.0.1',
    proxy: {
      '/api': {
        target: apiTarget,
        changeOrigin: true,
      },
    },
  },
})
