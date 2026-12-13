import { fileURLToPath, URL } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import { defineConfig, loadEnv } from 'vite'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  // Dev server forwards /api to the Go service; keep the port in sync with etc/config.yaml
  // (开发时 /api 转给 Go 服务；端口和 etc/config.yaml 的 Port 保持一致)
  const target = env.VITE_DEV_PROXY_TARGET || 'http://localhost:8888'
  return {
    plugins: [vue(), tailwindcss()],
    resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
    server: {
      host: '0.0.0.0',
      port: Number(env.VITE_DEV_PORT || 3000),
      proxy: { '/api': { target, changeOrigin: true } },
    },
    // Output is embedded into the Go binary by //go:embed all:dist (产物由 //go:embed all:dist 打进二进制)
    build: { outDir: 'dist', emptyOutDir: true },
  }
})
