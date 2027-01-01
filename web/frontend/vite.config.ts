import { defineConfig, searchForWorkspaceRoot } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import path from "path"

import { VitePWA } from 'vite-plugin-pwa'

// https://vite.dev/config/
export default defineConfig({
  plugins: [
    react(),
    tailwindcss(),
    VitePWA({
      registerType: 'autoUpdate',
      // Inline registration travels with the current HTML instead of a cached
      // registerSW.js. The new worker URL also bypasses old CDN copies of sw.js.
      injectRegister: 'inline',
      filename: 'service-worker.js',
      workbox: {
        skipWaiting: true,
        clientsClaim: true,
        globIgnores: ['**/SwaggerPage-*.js', '**/swagger-ui-bundle-*.js', '**/swagger-ui-*.css', '**/swagger-frame-*.js'],
        navigateFallbackDenylist: [
          /^\/swagger(?:[/?]|$)/,
          /^\/api\/v1\/docs(?:[/?]|$)/,
          /^\/api\/v1\/transcription\/(?:models|list|[^/?]+\/(?:status|transcript))\/?(?:\?|$)/,
        ],
      },
      includeAssets: ['jotist-icon.png', 'jotist-logo-light.svg', 'jotist-logo-dark.svg'],
      manifest: {
        name: 'Jotist',
        short_name: 'Jotist',
        description: 'Offline Audio Transcription',
        theme_color: '#6356E5',
        background_color: '#171923',
        display: 'standalone',
        orientation: 'any',
        start_url: '/',
        id: 'jotist-transcription',
        icons: [
          {
            src: 'jotist-icon.png',
            sizes: '1280x1280',
            type: 'image/png',
            purpose: 'any'
          }
        ]
      }
    })
  ],
  clearScreen: false, // Disable clear screen to preserve logs
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "./src"),
    },
  },
  build: {
    outDir: "dist",
    assetsDir: "assets",
    assetsInlineLimit: (filePath) => path.basename(filePath) === 'swagger-frame.js' ? false : undefined,
    rollupOptions: {
      output: {
        manualChunks: {
          // Separate vendor chunks for better caching
          'react-vendor': ['react', 'react-dom'],
          'ui-vendor': ['@radix-ui/react-dialog', '@radix-ui/react-popover', '@radix-ui/react-tooltip'],
          'markdown-vendor': ['react-markdown', 'remark-math', 'rehype-katex', 'rehype-highlight'],
          'table-vendor': ['@tanstack/react-table'],
          'lucide-vendor': ['lucide-react'],
        },
      },
    },
    // Improve performance by optimizing chunk sizes
    chunkSizeWarningLimit: 1000,
  },
  server: {
    fs: { allow: [searchForWorkspaceRoot(import.meta.dirname), path.resolve(import.meta.dirname, '../shared')] },
    proxy: {
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
      '/health': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
      '/ready': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
      '/install.sh': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
      '/install-cli.sh': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
      '/install.ps1': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      }
    }
  },
  base: "/",
})
