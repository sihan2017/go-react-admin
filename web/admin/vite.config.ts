/// <reference types="vitest/config" />
import path from 'path'
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { tanstackRouter } from '@tanstack/router-plugin/vite'
import { playwright } from '@vitest/browser-playwright'

// https://vite.dev/config/
export default defineConfig({
  base: '/admin/',
  plugins: [
    tanstackRouter({
      target: 'react',
      autoCodeSplitting: true,
    }),
    react(),
    tailwindcss(),
  ],
  resolve: {
    // recharts is pre-bundled by Vite's dep optimizer; without dedupe it pulls a
    // second React copy and hooks blow up with "reading 'useContext' of null".
    dedupe: ['react', 'react-dom'],
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  optimizeDeps: {
    // Pre-declare the heavier UI deps so the dev server / browser tests do not
    // discover them mid-run and reload the module graph (which yields duplicate
    // React instances and "Invalid hook call" errors).
    include: [
      'react',
      'react-dom',
      'react-dom/client',
      'react/jsx-runtime',
      '@radix-ui/react-checkbox',
      '@radix-ui/react-popover',
      '@radix-ui/react-select',
      '@tanstack/react-query',
      'date-fns',
      'date-fns/locale',
      'react-day-picker',
      'recharts',
    ],
  },
  server: {
    port: 5173,
    proxy: {
      '/api': 'http://localhost:8080',
      '/oauth': 'http://localhost:8080',
      '/.well-known': 'http://localhost:8080',
      '/oidc': 'http://localhost:8080',
      '/authorize': 'http://localhost:8080',
      '/userinfo': 'http://localhost:8080',
      '/revoke': 'http://localhost:8080',
      '/end_session': 'http://localhost:8080',
      '/keys': 'http://localhost:8080',
      '/config.js': 'http://localhost:8080',
    },
  },
  test: {
    silent: 'passed-only',
    unstubEnvs: true,
    browser: {
      enabled: true,
      provider: playwright(),
      instances: [{ browser: 'chromium' }],
    },
    coverage: {
      // include: ['src/**/*.{js,jsx,ts,tsx}'], // Uncomment to expand the report to all src/**/* so untested modules appear as 0% coverage.
      exclude: [
        'src/components/ui/**',
        'src/assets/**',
        'src/tanstack-table.d.ts',
        'src/routeTree.gen.ts',
        'src/test-utils/**',
        'src/routes/**',
      ],
    },
  },
})
