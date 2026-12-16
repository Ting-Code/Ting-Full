import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    // 开发时前端和接口同源，Cookie 与 CSRF 都不用处理跨域
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:8080',
        changeOrigin: false,
      },
      '/p': {
        target: 'http://127.0.0.1:8080',
        changeOrigin: false,
      },
    },
  },
});
