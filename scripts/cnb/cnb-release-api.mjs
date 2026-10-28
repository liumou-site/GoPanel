#!/usr/bin/env node
// ============================================================
//  Release 版本的最小 API 封装（只给 release-plugin.sh（及其调用方）用）
//
//  ── 为什么还需要它 ──────────────────────────────────────────
//  上传整段交给附件插件容器（插件自己取预签名地址、推字节、确认），
//  但插件只认「已存在的 Release」：它不会替你建版本，也改不了版本描述。
//  这两件事必须是 API 调用，于是抽成这一个小脚本：
//    · 宿主机有 cnb CLI → 走 CLI（本脚本不参与）；
//    · 宿主机只有 node   → 直接就调；
//    · 两样都没有       → 由插件镜像里的 node 跑（node:20-alpine 自带 fetch）。
//  只用 node 内置的 fetch / JSON —— 不装依赖、不需要 curl、不需要 jq。
//
//  ── 鉴权与地址 ──────────────────────────────────────────────
//  CNB_TOKEN（流水线自带）；CNB_API_ENDPOINT 优先，缺省 https://api.cnb.cool。
//
//  用法（与 cnb CLI 的 releases 子命令同名同参，省得两套写法）：
//    node cnb-release-api.mjs get-release-by-tag --repo <slug> --tag <tag> --verbose
//    node cnb-release-api.mjs post-release --repo <slug> --tag-name <tag> --name <tag> \
//         --make-latest true|false --prerelease --target-commitish <sha>
//    node cnb-release-api.mjs patch-release --repo <slug> --release-id <id> \
//         --prerelease --body-file <path>
//  成功：数据打到 stdout（--verbose 时为整个 JSON 响应），退出码 0
//  失败：原因打到 stderr，退出码 1
// ============================================================

import { readFile } from 'node:fs/promises';

const argv = process.argv.slice(2);
const cmd = argv.shift() || '';
const flags = new Map();
for (let i = 0; i < argv.length; i += 1) {
  const a = argv[i];
  if (!a.startsWith('--')) continue;
  const key = a.slice(2);
  const next = argv[i + 1];
  if (next === undefined || next.startsWith('--')) flags.set(key, true);
  else { flags.set(key, next); i += 1; }
}

const API = (process.env.CNB_API_ENDPOINT || 'https://api.cnb.cool').replace(/\/+$/, '');
const TOKEN = process.env.CNB_TOKEN || '';
const REPO = flags.get('repo') || process.env.CNB_REPO_SLUG || '';

function die(msg) {
  console.error(`[release-api] ${msg}`);
  process.exit(1);
}

if (!REPO) die('缺少 --repo（或 CNB_REPO_SLUG）');
if (!TOKEN) die('缺少 CNB_TOKEN —— 建版本 / 改描述需要鉴权');

async function call(method, path, body) {
  const res = await fetch(`${API}${path}`, {
    method,
    headers: {
      Authorization: `Bearer ${TOKEN}`,
      Accept: 'application/json',
      ...(body ? { 'Content-Type': 'application/json' } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  });
  const text = await res.text();
  let json;
  try { json = text ? JSON.parse(text) : {}; } catch { json = { raw: text }; }
  if (!res.ok) {
    // 错误响应照样解析得动，只是没有 data.id —— 把原文留证，别静默当空值
    die(`${method} ${path} → ${res.status} ${json.errmsg || json.message || text?.slice(0, 300)}`);
  }
  return json;
}

async function main() {
  if (cmd === 'get-release-by-tag') {
    const tag = flags.get('tag');
    if (!tag) die('get-release-by-tag 需要 --tag');
    const json = await call('GET', `/${REPO}/-/releases/tags/${encodeURIComponent(tag)}`);
    if (flags.get('verbose')) process.stdout.write(`${JSON.stringify(json, null, 2)}\n`);
    else process.stdout.write(`${json?.data?.id || json?.id || ''}\n`);
    return;
  }

  if (cmd === 'post-release') {
    const tag = flags.get('tag-name');
    if (!tag) die('post-release 需要 --tag-name');
    const json = await call('POST', `/${REPO}/-/releases`, {
      tag_name: tag,
      name: flags.get('name') || tag,
      body: flags.get('body') || '',
      make_latest: String(flags.get('make-latest') ?? 'false') === 'true',
      prerelease: flags.get('prerelease') === true || String(flags.get('prerelease')) === 'true',
      target_commitish: flags.get('target-commitish') || '',
    });
    process.stdout.write(`${JSON.stringify(json?.data || json)}\n`);
    return;
  }

  if (cmd === 'patch-release') {
    const id = flags.get('release-id');
    if (!id) die('patch-release 需要 --release-id');
    const body = {};
    if (flags.get('prerelease') !== undefined) {
      body.prerelease = flags.get('prerelease') === true || String(flags.get('prerelease')) === 'true';
    }
    if (flags.get('make-latest') !== undefined) {
      body.make_latest = String(flags.get('make-latest')) === 'true';
    }
    const file = flags.get('body-file');
    if (file) body.body = await readFile(file, 'utf8');
    const json = await call('PATCH', `/${REPO}/-/releases/${id}`, body);
    process.stdout.write(`${JSON.stringify(json?.data || json)}\n`);
    return;
  }

  die(`不认识的子命令：${cmd || '(空)'}（支持 get-release-by-tag / post-release / patch-release）`);
}

main().catch((e) => die(e?.message || String(e)));
