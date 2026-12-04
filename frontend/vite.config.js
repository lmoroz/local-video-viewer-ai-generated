import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import Components from 'unplugin-vue-components/vite'
import tailwindcss from '@tailwindcss/vite'
import wails from '@wailsio/runtime/plugins/vite'

// Media (<video>, <img>) is redirected by /api/file to the backend's loopback
// media server on a random port, hence http://127.0.0.1:* in img-src/media-src.
const csp = `
  <meta http-equiv="Content-Security-Policy" content="
    default-src 'self';
    script-src 'self' 'unsafe-inline';
    style-src 'self' 'unsafe-inline' https://fonts.googleapis.com;
    font-src 'self' data: https://fonts.gstatic.com;
    img-src 'self' data: http://127.0.0.1:*;
    media-src 'self' data: blob: http://127.0.0.1:*;
    connect-src 'self';
  ">
`

// https://vite.dev/config/
export default defineConfig(({ command }) => ({
  base: './',
  // `wails3 dev` proxies to tcp4 127.0.0.1; Vite's default "localhost" may bind ::1 only.
  server: {
    host: '127.0.0.1',
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true
  },
  build: {
    target: 'es2018',
    chunkSizeWarningLimit: 800,
    rollupOptions: {
      output: {
        manualChunks: {
          'video-player': ['video.js', '@videojs/http-streaming'],
          'vue-vendor': ['vue', 'vue-router', '@vueuse/core']
        }
      }
    }
  },
  plugins: [
    vue(),
    Components({
      dirs: ['src'],
      deep: true
    }),
    tailwindcss(),
    wails('./bindings'),
    {
      name: 'inject-csp-production',
      transformIndexHtml(html) {
        // CSP only in production builds: the Vite dev server needs inline HMR scripts.
        return command === 'build' ? html.replace('<head>', `<head>${csp}`) : html
      }
    }
  ],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
      '@bindings': fileURLToPath(new URL('./bindings', import.meta.url))
    }
  }
}))
