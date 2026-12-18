/** 最新 Release 数据类型与请求：优先同源边缘函数 /api/release（实时读 CNB），失败时读构建期快照 /api/release.json */

export type ReleaseKind = 'binary' | 'checksums' | 'other';

export interface ReleaseAsset {
  name: string;
  kind: ReleaseKind;
  arch: string;
  size: number;
  sha256: string;
  url: string;
}

export interface LatestRelease {
  tag: string;
  version: string;
  publishedAt: string;
  releaseUrl: string;
  assets: ReleaseAsset[];
}

const KINDS: ReleaseKind[] = ['binary', 'checksums', 'other'];
const CNB_PREFIX = 'https://cnb.cool/';

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

function parseAsset(raw: unknown): ReleaseAsset | null {
  if (!isRecord(raw)) return null;
  const { name, kind, arch, size, sha256, url } = raw;
  if (typeof name !== 'string' || typeof url !== 'string' || !url.startsWith(CNB_PREFIX)) return null;
  return {
    name,
    kind: KINDS.includes(kind as ReleaseKind) ? (kind as ReleaseKind) : 'other',
    arch: typeof arch === 'string' ? arch : '',
    size: typeof size === 'number' && Number.isFinite(size) ? size : 0,
    sha256: typeof sha256 === 'string' ? sha256 : '',
    url,
  };
}

/** 校验边缘函数返回的数据结构，异常数据一律丢弃 */
export function parseLatestRelease(raw: unknown): LatestRelease | null {
  if (!isRecord(raw)) return null;
  const { tag, version, publishedAt, releaseUrl, assets } = raw;
  if (typeof tag !== 'string' || !/^v?\d+\.\d+\.\d+$/.test(tag)) return null;
  if (typeof releaseUrl !== 'string' || !releaseUrl.startsWith(CNB_PREFIX)) return null;
  const parsedAssets = Array.isArray(assets) ? assets.map(parseAsset) : [];
  return {
    tag,
    version: typeof version === 'string' ? version : tag.replace(/^v/, ''),
    publishedAt: typeof publishedAt === 'string' ? publishedAt : '',
    releaseUrl,
    assets: parsedAssets.filter((a): a is ReleaseAsset => a !== null),
  };
}

/** 数据来源：边缘函数实时结果优先；静态部署（只有构建产物、没有函数）时退回构建期快照 */
const SOURCES = ['/api/release', '/api/release.json'];

async function requestFrom(url: string, signal: AbortSignal): Promise<LatestRelease | null> {
  try {
    const res = await fetch(url, { signal, headers: { accept: 'application/json' } });
    if (!res.ok) {
      console.warn(`[release] ${url} 返回 HTTP ${res.status}`);
      return null;
    }
    const parsed = parseLatestRelease(await res.json());
    if (!parsed) console.warn(`[release] ${url} 返回的数据结构不符合预期`);
    return parsed;
  } catch (err) {
    console.warn(`[release] 请求 ${url} 失败`, err);
    return null;
  }
}

async function request(): Promise<LatestRelease | null> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), 6000);
  try {
    for (const url of SOURCES) {
      const release = await requestFrom(url, controller.signal);
      if (release) return release;
    }
    console.warn('[release] 实时接口与构建期快照均不可用，降级为静态链接');
    return null;
  } finally {
    clearTimeout(timer);
  }
}

let inflight: Promise<LatestRelease | null> | null = null;

/** 获取最新版本；同一页面生命周期内只请求一次，失败返回 null 交给 UI 降级 */
export function fetchLatestRelease(): Promise<LatestRelease | null> {
  if (!inflight) inflight = request();
  return inflight;
}

/** 字节数转可读体积，如 22215209 → 21.2 MB */
export function formatBytes(bytes: number): string {
  if (bytes <= 0) return '';
  const mb = bytes / 1024 / 1024;
  if (mb >= 1) return `${mb.toFixed(1)} MB`;
  return `${Math.max(1, Math.round(bytes / 1024))} KB`;
}

/** ISO 时间转 2026-12-18；解析失败返回空串 */
export function formatReleaseDate(iso: string): string {
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? '' : date.toISOString().slice(0, 10);
}