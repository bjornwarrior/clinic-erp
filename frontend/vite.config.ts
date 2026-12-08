import fs from 'node:fs'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

const backendProxyTarget =
  process.env.VITE_PROXY_TARGET ||
  (fs.existsSync('/.dockerenv') ? 'http://backend:8080' : 'http://localhost:8080')

// https://vite.dev/config/
export default defineConfig({
  devtools: {
    // Remove this `apply` property to enable devtools for build as well
    apply: 'serve',
  },
  plugins: [tailwindcss(), react()],
  server: {
    proxy: {
      '/uploads': {
        target: backendProxyTarget,
        changeOrigin: true,
      },
      '/api/v1/uploads': {
        target: backendProxyTarget,
        changeOrigin: true,
      },
    },
  },
})
