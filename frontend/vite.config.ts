import { defineConfig } from 'vite'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig({
  plugins: [tailwindcss()],
  server: { fs: { allow: [new URL("..", import.meta.url).pathname] }, proxy: {
    '/api': { target: 'http://127.0.0.1:8080', ws: true },
    '/healthz': 'http://127.0.0.1:8080',
  } },
})
