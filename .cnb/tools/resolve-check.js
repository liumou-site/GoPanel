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
    if (owner.has(k)) {
      console.error(`❌ 顶层 key 冲突：「${k}」同时出现在 ${owner.get(k)} 与 ${rel}`);
      problems++;
    } else {
      owner.set(k, rel);
    }
  }
  for (const r of refs) allRefs.push({ rel, r });
}

for (const { rel, r } of allRefs) {
  // 逐级命中即可（`.env-cn` 下文再取 `dev`）
  if (!owner.has(r[0])) {
    console.error(`❌ 悬空引用：${rel} 引用 ${r.join('.')}，但找不到顶层 key「${r[0]}」`);
    problems++;
  }
}

if (problems === 0) {
  console.log(`✅ include 解析自检通过：${files.length} 个文件、${allRefs.length} 处 !reference、无顶层 key 冲突`);
} else {
  process.exitCode = 1;
}
