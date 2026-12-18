// EdgeOne Pages Edge Function：GET /api/release
// 实时读取 CNB 公开的最新 Release 页面，提取版本号与各平台安装包直链，
// 供官网「部署 → 直接下载」区块展示。结果带 CDN 缓存头，避免每次访问都回源 CNB。
//
// 说明：CNB OpenAPI（api.cnb.cool）匿名访问返回 401，所以这里与 install.sh 一样，
// 解析公开的 Releases 页面（/releases/latest 会 307 到最新 tag 页面）。

const REPO = 'liumou178/GoPanel';
const ORIGIN = 'https://cnb.cool';
const LATEST_PAGE = `${ORIGIN}/${REPO}/-/releases/latest`;
const ASSET_PATH_RE = new RegExp(`/${REPO}/-/releases/download/([^/"'\\\\]+)/([^"'<>\\\\]+)`, 'g');

const JSON_HEADERS = {
  'content-type': 'application/json; charset=utf-8',
  'cache-control': 'public, max-age=300, s-maxage=600, stale-while-revalidate=3600',
};

function jsonResponse(data, status = 200, headers = JSON_HEADERS) {
  return new Response(JSON.stringify(data), { status, headers });
}

/** 读取 Next.js 注入的 __NEXT_DATA__；页面改版或解析失败时返回 null，由调用方回退正则解析。 */
function readNextData(html) {
  const matched = html.match(/<script id="__NEXT_DATA__"[^>]*>([\s\S]*?)<\/script>/);
  if (!matched) return null;
  try {
    return JSON.parse(matched[1]);
  } catch (err) {
    console.error('[api/release] __NEXT_DATA__ 解析失败，回退正则解析', err);
    return null;
  }
}

/** 按文件名判断安装包类型与架构。 */
function pickKind(name) {
  if (name === 'SHA256SUMS' || name.endsWith('.sha256')) return { kind: 'checksums', arch: '' };
  const binary = name.match(/^GoPanel(?:-statistics)?-linux-(amd64|arm64)\.tar\.gz$/);
  if (binary) return { kind: 'binary', arch: binary[1] };
  return { kind: 'other', arch: '' };
}

function normalizeAsset(name, path, size, sha256) {
  const { kind, arch } = pickKind(name);
  return {
    name,
    kind,
    arch,
    size: Number(size) || 0,
    sha256: typeof sha256 === 'string' ? sha256 : '',
    url: ORIGIN + path,
  };
}

/** 优先用结构化数据；拿不到资产时回退到正则扫描页面里的下载路径。 */
function extractAssets(html, release) {
  const rawAssets = Array.isArray(release?.assets) ? release.assets : [];
  const structured = rawAssets
    .filter((a) => a && typeof a.name === 'string' && typeof a.path === 'string')
    .map((a) => normalizeAsset(a.name, a.path, a.sizeInByte, a.hashValue));
  if (structured.length > 0) return structured;

  const fallback = new Map();
  for (const m of html.matchAll(ASSET_PATH_RE)) {
    const path = `/${REPO}/-/releases/download/${m[1]}/${m[2]}`;
    fallback.set(m[2], normalizeAsset(m[2], path, 0, ''));
  }
  return [...fallback.values()];
}

function extractRelease(html, finalUrl) {
  const nextData = readNextData(html);
  const pageProps = nextData?.props?.pageProps ?? {};
  const release = pageProps.releasesDetailData?.release ?? null;
  const tagFromRef = typeof release?.tagRef === 'string' ? release.tagRef.replace(/^refs\/tags\//, '') : '';
  const tag = tagFromRef || pageProps.tagName || finalUrl.match(/\/tag\/([^/?#]+)/)?.[1] || '';
  if (!tag) return null;
  return {
    tag,
    version: tag.replace(/^v/, ''),
    publishedAt: release?.publishedAt || release?.createdAt || '',
    releaseUrl: `${ORIGIN}/${REPO}/-/releases/tag/${tag}`,
    assets: extractAssets(html, release),
  };
}

async function handler() {
  try {
    const upstream = await fetch(LATEST_PAGE, {
      headers: { accept: 'text/html', 'user-agent': 'gopanel-site-release-bot' },
      redirect: 'follow',
    });
    if (!upstream.ok) throw new Error(`CNB 返回 HTTP ${upstream.status}`);
    const release = extractRelease(await upstream.text(), upstream.url);
    if (!release) throw new Error('未能从 CNB 页面解析出 Release 信息');
    return jsonResponse(release);
  } catch (err) {
    console.error('[api/release] 获取 CNB 最新 Release 失败', err);
    return jsonResponse({ error: 'release_unavailable' }, 502, {
      'content-type': 'application/json; charset=utf-8',
      'cache-control': 'no-store',
    });
  }
}

export const onRequestGet = handler;
export default handler;