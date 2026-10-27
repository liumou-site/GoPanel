import { defineConfig, type Plugin } from "vite";
import react from "@vitejs/plugin-react";
import { resolve } from "path";
import { existsSync, writeFileSync } from "node:fs";

/**
 * keepGitkeep 构建会清空 dist/，而 dist/.gitkeep 是入库的占位文件
 * （保证干净检出下 go:embed 有匹配文件可编译，见 frontend/embed.go），
 * 构建结束后补回，避免工作区每次构建后都出现占位文件被删的假变更。
 */
function keepGitkeep(): Plugin {
  return {
    name: "keep-gitkeep",
    closeBundle() {
      const marker = resolve(import.meta.dirname, "dist/.gitkeep");
      if (!existsSync(marker)) writeFileSync(marker, "");
    },
  };
}

/**
 * 统计站构建配置。
 *
 * 与管理端（frontend/management）同栈：React 19 + antd 6 + Vite。
 * 产物直接落在 frontend/statistics/dist —— 那里就是 go:embed 的目标，
 * 统计端形态（[statistics] enabled）下由它提供公共统计页。
 *
 * 有两个差异是刻意的：
 *   - base 固定 "/"：统计端是独立站点（statistics.gopanel.liumou.site），
 *     不跟管理端的 VITE_BASE 自定义前缀部署形态走；
 *   - 接口前缀固定 /api：统计端只有一个接口命名空间，没有多节点反代那套前缀。
 */
export default defineConfig(() => ({
  base: "/",
  plugins: [react(), keepGitkeep()],
  resolve: {
    alias: { "@": resolve(import.meta.dirname, "src") },
  },
  server: {
    host: "0.0.0.0",
    port: 3004,
    strictPort: false,
    proxy: {
      "/api": {
        target: process.env.VITE_API_PROXY_TARGET || "http://127.0.0.1:12396",
        changeOrigin: true,
        secure: false,
      },
    },
  },
  build: {
    target: "esnext",
    outDir: "dist",
    assetsDir: "assets",
    sourcemap: false,
  },
}));
