import { defineConfig, type Plugin } from 'vite';
import react from '@vitejs/plugin-react';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import type { IncomingMessage, ServerResponse } from 'node:http';

type Middleware = (req: IncomingMessage, res: ServerResponse, next: () => void) => void;

const RELEASE_FN = path.resolve(process.cwd(), 'edge-functions/api/release.js');

/**
 * 本地 dev / preview 没有 EdgeOne 边缘函数运行时，
 * 这里直接调用同一个 edge-functions/api/release.js 提供 /api/release，
 * 保证本地预览与线上（EdgeOne Pages Functions）行为一致。
 */
function releaseApiPlugin(): Plugin {
  const attach = (middlewares: { use: (fn: Middleware) => void }) => {
    middlewares.use(async (req, res, next) => {
      if (!req.url || !req.url.startsWith('/api/release')) {
        next();
        return;
      }
      try {
        const mod = await import(/* @vite-ignore */ pathToFileURL(RELEASE_FN).href);
        const handler = mod.default ?? mod.onRequestGet;
        const response: Response = await handler({ request: new Request(`http://127.0.0.1${req.url}`) });
        res.statusCode = response.status;
        response.headers.forEach((value, key) => res.setHeader(key, value));
        res.end(await response.text());
      } catch (err) {
        console.error('[release-api] 本地执行边缘函数失败', err);
        res.statusCode = 502;
        res.setHeader('content-type', 'application/json; charset=utf-8');
        res.end(JSON.stringify({ error: 'release_unavailable' }));
      }
    });
  };

  return {
    name: 'gopanel-release-api',
    configureServer(server) {
      attach(server.middlewares);
    },
    configurePreviewServer(server) {
      attach(server.middlewares);
    },
  };
}

export default defineConfig({
  plugins: [react(), releaseApiPlugin()],
  resolve: {
    alias: {
      '@': new URL('./src', import.meta.url).pathname,
    },
  },
  server: {
    port: 4173,
    host: true,
  },
  preview: {
    port: 4173,
    host: '127.0.0.1',
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    target: 'es2020',
    cssCodeSplit: true,
  },
});