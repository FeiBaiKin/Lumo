import path from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// Console 构建产物输出到 web/dist，由后端在运行时直接从磁盘提供静态资源。
// base 必须与后端挂载路径 /console/ 一致，否则 index.html 里的资源地址会 404。
export default defineConfig({
  base: "/console/",
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
  build: {
    outDir: path.resolve(import.meta.dirname, "./dist"),
    emptyOutDir: true,
    sourcemap: false,
    chunkSizeWarningLimit: 1024,
    rollupOptions: {
      output: {
        // React 与路由单独成包：它们几乎不随版本变化，拆出来之后升级 Lumo 时
        // 浏览器缓存里这一份还能继续用，只需重新下载改过的业务代码。
        manualChunks(id) {
          if (
            /[\\/]node_modules[\\/](react|react-dom|react-router|scheduler)[\\/]/.test(
              id,
            )
          ) {
            return "vendor-react";
          }
          return undefined;
        },
      },
    },
  },
  server: {
    port: 5173,
    proxy: {
      // 开发态把 API 请求代理到本地 Go 服务，避免 CORS 与 Cookie 问题。
      "/api": { target: "http://127.0.0.1:8080", changeOrigin: true },
      "/apis": { target: "http://127.0.0.1:8080", changeOrigin: true },
      "/healthz": { target: "http://127.0.0.1:8080", changeOrigin: true },
      // 附件由后端以静态文件提供。不代理的话，HMR 模式下后台里的每张图
      // （附件库、选择器、封面预览）都是破图，走查时会误以为是界面坏了。
      "/uploads": { target: "http://127.0.0.1:8080", changeOrigin: true },
    },
  },
});
