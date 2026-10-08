#!/usr/bin/env node
/**
 * .cnb.yml include 合并 + !reference 解析自检
 *
 * 背景：cnb-pipeline skill 的 validator 只校验单文件，**不解析 include**，
 * 因此每个片段文件（只含 `.xxx` 引用源、无分支触发）都会误报
 * 「stages 数组至少需要 1 个元素」；`.cnb.yml` 聚合校验通过不代表合并后正确。
 *
 * 本脚本做两件事（零依赖，只用 node 内置模块 + 手工实现的轻量 YAML 处理）：
 *   1. 顶层 key 冲突检查：include 合并语义是「数组追加、对象同名键覆盖（非深合并）」，
 *      各文件顶层 key / `!reference` 目标 key 必须全局唯一；
 *   2. 悬空引用检查：所有 `!reference [a, b, ...]` 的目标必须能在某个文件里找到。
 *
 * 用法：node .cnb/tools/resolve-check.js
 */
'use strict';

const fs = require('fs');
const path = require('path');

const ROOT = path.resolve(__dirname, '..', '..');
const ENTRY = path.join(ROOT, '.cnb.yml');

/** 轻量行扫描：取顶层缩进为 0 的 key，以及所有 `!reference [...]` 的引用路径 */
function scan(file) {
  const src = fs.readFileSync(file, 'utf8');
  const topKeys = [];
  const refs = [];
  for (const raw of src.split('\n')) {
    // 跳过整行注释：注释里的示例引用（如 env.yml 的用法说明）不是真实引用
    if (/^\s*#/.test(raw)) continue;
    if (/^\S/.test(raw) && !raw.startsWith('#') && raw.includes(':')) {
      topKeys.push(raw.slice(0, raw.indexOf(':')).trim());
    }
    for (const m of raw.matchAll(/!reference\s*\[\s*([^\]]+)\]/g)) {
      refs.push(m[1].split(',').map((s) => s.trim()).filter(Boolean));
    }
  }
  return { topKeys, refs };
}

/** 从入口文件解析 include 列表（支持 `- path` 形式） */
const entry = scan(ENTRY);
const includes = fs
  .readFileSync(ENTRY, 'utf8')
  .split('\n')
  .map((l) => l.trim())
  .filter((l) => /^-\s+\.cnb\/[\w.-]+\.ya?ml$/.test(l))
  .map((l) => l.replace(/^-\s+/, ''));

// ⚠️ ISSUE #75：「分支兜底 key」是**合并语义**而非冲突 ——
//   平台按事件合并多个文件里的同名分支 key（本仓库原本就靠这个：
//   `.cnb/dev.yml` 的 `master:` 与 `.cnb/release.yml` 的 `"$":` 各管一类事件，
//   合并后才是一棵完整的配置树）。因此 `$` / `**` 允许多文件出现；
//   **其余顶层 key 仍然必须全局唯一**（片段 key、include 等 —— 重名就是
//   后者静默覆盖前者，那才是本工具要抓的东西）。
//   ⚠️ 别把这个豁免推广到具体分支名（master / main）：本仓库里它们目前也各写一份，
//      但「多文件写同一个 master:」在合并语义下是**事件合并**，同样合法；
//      故这里干脆只豁免 `$` / `**` 两个兜底 key —— 具体分支名若哪天重复出现，
//      报出来让人看一眼反而更好（假阳性代价小，漏报代价是静默覆盖）。
const MERGE_KEYS = ['$', '**'];
const hasBranchKey = (k) => {
  try {
    return MERGE_KEYS.includes(JSON.parse(k));
  } catch {
    return MERGE_KEYS.includes(k);
  }
};

const files = ['.cnb.yml', ...includes];
const owner = new Map(); // 顶层 key -> 文件
const allRefs = [];
let problems = 0;

for (const rel of files) {
  const abs = path.join(ROOT, rel);
  if (!fs.existsSync(abs)) {
    console.error(`❌ include 的文件不存在：${rel}`);
    problems++;
    continue;
  }
  const { topKeys, refs } = scan(abs);
  for (const k of topKeys) {
    // 分支兜底 key 按「合并语义」处理：多个文件各写一份不是冲突（见下方说明）
    if (hasBranchKey(k)) continue;
    if (owner.has(k)) {
      console.error(`❌ 顶层 key 冲突：「${k}」同时出现在 ${owner.get(k)} 与 ${rel}`);
      problems++;
    } else {
      owner.set(k, rel);
    }
  }
  for (const r of refs) allRefs.push({ rel, r });
}

// ⚠️ ISSUE #75：「分支兜底 key」是**合并语义**而非冲突 ——
//   平台按事件合并多个文件里的同名分支 key（本仓库原本就靠这个：
//   `.cnb/dev.yml` 的 `master:` 与 `.cnb/release.yml` 的 `"$":` 各管一类事件，
//   合并后才是一棵完整的配置树）。因此 `$` / `**` / 具体分支名这几个 key
//   允许多文件出现；**其余顶层 key 仍然必须全局唯一**（片段 key、include 等，
//   重名就是后者静默覆盖前者）。
//   真正要防的是「同名**片段**被两份定义覆盖」，那条判据不受本豁免影响。
// 引用可能指向分支兜底 key（如 `!reference ["$", ...]`），豁免后按「可合并」放行

for (const { rel, r } of allRefs) {
  // 逐级命中即可（`.env-cn` 下文再取 `dev`）
  if (!owner.has(r[0]) && !hasBranchKey(r[0])) {
    console.error(`❌ 悬空引用：${rel} 引用 ${r.join('.')}，但找不到顶层 key「${r[0]}」`);
    problems++;
  }
}

if (problems === 0) {
  console.log(`✅ include 解析自检通过：${files.length} 个文件、${allRefs.length} 处 !reference、无顶层 key 冲突（分支兜底 key 按合并语义豁免）`);
} else {
  process.exitCode = 1;
}
