import { defineConfig, loadEnv, type Plugin } from "vite";
import react from "@vitejs/plugin-react";
import { resolve } from "path";
import { existsSync, readFileSync, writeFileSync } from "node:fs";

/** package.json 版本号：构建期注入 __APP_VERSION__（关于系统页展示用） */
const appVersion = (
  JSON.parse(
    readFileSync(resolve(import.meta.dirname, "package.json"), "utf-8"),
  ) as { version?: string }
).version;

/**
 * keepGitkeep 构建会清空 dist/，而 dist/.gitkeep 是入库的占位文件
 * （保证干净检出下 go:embed 有匹配文件可编译，见 .gitignore 与 embed.go），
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

export default defineConfig(({ mode }: { mode: string }) => {
  const env = loadEnv(mode, process.cwd(), "");

  // 部署基路径：值为 `/` 时表示根路径部署（默认）。
  // 通过 VITE_BASE=/admin/ 可在自定义前缀下部署（CI 传 --base 或环境变量均可）。
  const base = env.VITE_BASE || "/";

  return {
    base,
    plugins: [react(), keepGitkeep()],
    define: {
      __APP_VERSION__: JSON.stringify(appVersion || "dev"),
    },
    resolve: {
      alias: {
        "@": resolve(import.meta.dirname, "src"),
      },
    },
    server: {
      host: "0.0.0.0",
      port: 3003,
      strictPort: false,
      proxy: {
        "/api": {
          target: env.VITE_API_PROXY_TARGET || "http://10.18.33.250:12395",
          changeOrigin: true,
          secure: false,
          // 容器/任务日志走 /api 下的 WebSocket；不开启 ws 代理时本地开发会
          // 永久停在「连接中」，看不到实时日志。
          ws: true,
        },
        // 验证码图片兜底路径（/captcha/<id>.png）：接口返回的 captchaURL 为
        // 根路径地址，开发环境必须代理到后端才能渲染（主流程已用内嵌 base64
        // data URL 渲染，此处兜底 captchaURL 回退场景）
        "/captcha": {
          target: env.VITE_API_PROXY_TARGET || "http://10.18.33.250:12395",
          changeOrigin: true,
          secure: false,
        },
        // 网页终端 WebSocket（/term/client/ssh、/server/ptyWS）走后端真实路径
        "/term": {
          target: env.VITE_API_PROXY_TARGET || "http://10.18.33.250:12395",
          changeOrigin: true,
          secure: false,
          ws: true,
        },
        "/server": {
          target: env.VITE_API_PROXY_TARGET || "http://10.18.33.250:12395",
          changeOrigin: true,
          secure: false,
          ws: true,
        },
      },
    },
    build: {
      target: "esnext",
      outDir: "dist",
      assetsDir: "assets",
      sourcemap: mode !== "production",
    },
  };
});
