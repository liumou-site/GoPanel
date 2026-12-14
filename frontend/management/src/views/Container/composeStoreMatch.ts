/**
 * 编排来源判定（纯前端）：匹配商店已安装应用，决定删除走「应用卸载」还是
 * 「编排默认删除」。
 *
 * 后端编排列表不下发来源字段，这里用已安装应用列表在内存比对：
 * - 强判据：编排 compose 文件所在目录 === 安装记录 WorkDir（相对 / 绝对均可）。
 *   商店应用的编排固定写在 `<WorkDir>/compose.yaml`，路径是硬事实，即使
 *   项目名被手工改写也能命中。
 * - 弱判据：compose 项目名默认取工作目录基名 ≈ 应用 Ident，在路径信息不足
 *   （label 缺失等）时回退用它，并排除路径明确指向别处的记录。
 *
 * 命中后返回完整安装记录，可直接交给 Store/UninstallModal；卸载接口本身会
 * 执行 compose down 并删除安装记录，无需前端额外清理。
 */
import { getStoreInstalled } from "@/api/storeInstalled";
import type { DockerComposeItem } from "@/types/container/response";
import type { StoreInstalledItem } from "@/types/store/response";

/** 单次取全量：后端 installedScanLimit 为 2000，分页只作 total 超限时兜底 */
const STORE_PAGE_SIZE = 500;
const STORE_MAX_PAGES = 8;

/** 拉取全部已安装应用（含离线导入；不过滤 type，避免离线记录 type 为空被漏掉） */
export async function loadStoreInstalled(): Promise<StoreInstalledItem[]> {
  const first = await getStoreInstalled({ page: 1, size: STORE_PAGE_SIZE });
  const rows = [...(first?.items ?? [])];
  const total = first?.total ?? rows.length;
  const pages = Math.min(Math.ceil(total / STORE_PAGE_SIZE), STORE_MAX_PAGES);
  const seen = new Set(rows.map((r) => r.id));
  for (let page = 2; page <= pages; page++) {
    const res = await getStoreInstalled({ page, size: STORE_PAGE_SIZE });
    for (const row of res?.items ?? []) {
      if (seen.has(row.id)) continue;
      seen.add(row.id);
      rows.push(row);
    }
  }
  return rows;
}

/** 路径归一：统一分隔符、去掉前导 ./ 与末尾 / */
function normPath(p: string): string {
  return p.trim().replace(/\\/g, "/").replace(/^\.\//, "").replace(/\/+$/, "");
}

/** compose 配置文件所在目录集合（label 可能仍带逗号分隔的旧格式） */
function composeConfigDirs(configFiles: string[] = []): string[] {
  const dirs: string[] = [];
  for (const raw of configFiles) {
    for (const part of String(raw).split(",")) {
      const path = normPath(part);
      const idx = path.lastIndexOf("/");
      if (idx > 0) dirs.push(path.slice(0, idx));
    }
  }
  return dirs;
}

/** compose 项目名由目录名规范化而来（小写、剔除非法字符），放宽后再比一次 */
function identMatches(projectName: string, ident: string): boolean {
  const name = projectName.trim().toLowerCase();
  const key = ident.trim().toLowerCase();
  if (!name || !key) return false;
  return key === name || key.replace(/[^a-z0-9_-]/g, "") === name;
}

/**
 * 安装记录与编排目录的关系：
 * match=明确属于该应用；mismatch=明确不属于；unknown=信息不足，交给项目名判据。
 */
function pathVerdict(
  item: StoreInstalledItem,
  dirs: string[],
): "match" | "mismatch" | "unknown" {
  const rel = normPath(item.work_dir || "");
  const abs = normPath(item.work_dir_abs || "");
  if (dirs.length === 0 || (!rel && !abs)) return "unknown";
  const same = (dir: string, work: string) =>
    dir === work || dir.endsWith(`/${work}`) || work.endsWith(`/${dir}`);
  for (const dir of dirs) {
    if ((rel && same(dir, rel)) || (abs && same(dir, abs))) return "match";
  }
  return "mismatch";
}

/** 在已安装应用中查找当前编排对应的商店安装记录；未命中返回 undefined */
export function findStoreInstall(
  project: DockerComposeItem,
  installed: StoreInstalledItem[],
): StoreInstalledItem | undefined {
  const dirs = composeConfigDirs(project.config_files);
  return installed.find((item) => {
    if (item.type === "binary") return false;
    const verdict = pathVerdict(item, dirs);
    if (verdict === "match") return true;
    if (verdict === "mismatch") return false;
    return identMatches(project.name, item.ident);
  });
}
