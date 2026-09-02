import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import path from 'path'

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  server: {
    port: 35173,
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
        target: 'http://localhost:38010',
        changeOrigin: true,
      },
    },
  },
})