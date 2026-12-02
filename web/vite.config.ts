import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig(({ mode }) => {
  const preview = mode === 'preview'
  return {
    plugins: [vue(), tailwindcss()],
    build: preview
      ? {
          outDir: 'dist-preview',
          emptyOutDir: true,
          rollupOptions: {
            input: 'preview.html',
          },
        }
      : undefined,
    server: {
      host: '127.0.0.1',
      port: 5173,
      proxy: {
        '/api': 'http://127.0.0.1:8080',
        '/healthz': 'http://127.0.0.1:8080',
        '/readyz': 'http://127.0.0.1:8080',
      },
    },
    test: {
      environment: 'jsdom',
      include: ['src/**/*.test.ts'],
    },
  }
})
