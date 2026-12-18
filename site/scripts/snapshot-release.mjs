// 构建期快照：调用同一个边缘函数逻辑读取 CNB 最新 Release，
// 写入 public/api/release.json（随构建产物一起发布）。
// 作用：部署环境没有运行 /api/release 边缘函数时（例如只上传静态 dist），
// 前端仍能显示构建时刻的最新版本号与下载直链；失败只告警，不阻断构建。
import { mkdirSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import handler from '../edge-functions/api/release.js';

const outDir = fileURLToPath(new URL('../public/api/', import.meta.url));
const outFile = `${outDir}release.json`;

try {
  const res = await handler({ request: new Request('http://localhost/api/release') });
  if (!res.ok) throw new Error(`边缘函数返回 HTTP ${res.status}`);
  const data = await res.json();
  mkdirSync(outDir, { recursive: true });
  writeFileSync(outFile, `${JSON.stringify(data)}\n`, 'utf8');
  console.log(`[snapshot-release] 已写入 ${data.tag}（${Array.isArray(data.assets) ? data.assets.length : 0} 个资产）`);
} catch (err) {
  console.warn('[snapshot-release] 获取 CNB 最新 Release 失败，跳过构建期快照：', err instanceof Error ? err.message : err);
}