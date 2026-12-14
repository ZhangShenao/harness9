import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// 开发模式下由 Vite 代理核心 API 到 harness9-server，避免浏览器跨域；
// 生产模式可直接由 Go 服务托管 web/dist（单端口部署）。
const backend = process.env.VITE_BACKEND ?? "http://127.0.0.1:8787";

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    strictPort: true,
    proxy: {
      "/runs": { target: backend, changeOrigin: false },
      "/api": { target: backend, changeOrigin: false },
      "/healthz": { target: backend, changeOrigin: false },
    },
  },
  build: {
    outDir: "dist",
    chunkSizeWarningLimit: 1200,
  },
});
