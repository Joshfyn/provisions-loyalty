/// <reference types="vitest/config" />
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'
import { VitePWA } from 'vite-plugin-pwa'

// The till talks to the loyalty service on the same origin, so no CORS is needed.
const api = process.env.LOYALTY_API_URL ?? 'http://localhost:8080'
const proxy = { '/api': api, '/health': api }
// GitHub Codespaces serves forwarded ports on *.app.github.dev
const allowedHosts = ['.app.github.dev']

export default defineConfig({
  plugins: [
    react(),
    VitePWA({
      registerType: 'autoUpdate',
      includeAssets: ['icon.svg'],
      manifest: {
        name: 'Provisions Till',
        short_name: 'Till',
        description: 'Cashier app for the frozen foods and provisions store',
        theme_color: '#14532d',
        background_color: '#f6f5f1',
        display: 'standalone',
        start_url: '/',
        icons: [
          { src: 'icon-192.png', sizes: '192x192', type: 'image/png' },
          { src: 'icon-512.png', sizes: '512x512', type: 'image/png' },
          { src: 'icon.svg', sizes: 'any', type: 'image/svg+xml', purpose: 'any' },
        ],
      },
      workbox: {
        globPatterns: ['**/*.{js,css,html,svg,png,woff2}'],
        navigateFallback: '/index.html',
        navigateFallbackDenylist: [/^\/api\//, /^\/health/],
      },
    }),
  ],
  server: { proxy, allowedHosts },
  preview: { proxy, allowedHosts },
  test: { environment: 'node' },
})
