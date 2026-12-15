/** 绑定组草稿的前端校验：与后端 NormalizeBindGroupBinds 保持同一口径。 */
import type { LXCBindMount } from "@/types/container/lxc_image";

const ABS_PATH = /^\//;

/** 校验绑定组名称与条目；返回空串表示通过。 */
export function validateLXCBindGroupDraft(value: {
  name: string;
  binds: LXCBindMount[];
}): string {
  if (!value.name.trim()) return "请填写绑定组名称";
  if (value.binds.length === 0) return "至少添加一条目录绑定";
  for (const bind of value.binds) {
    const source = bind.source.trim();
    const target = bind.target.trim();
    if (!ABS_PATH.test(source) || !ABS_PATH.test(target)) {
      return "宿主机目录与容器内路径都必须是绝对路径";
    }
    if (source.includes("..") || target.includes("..")) {
      return "路径不能包含 ..";
    }
  }
  const sources = new Set<string>();
  const targets = new Set<string>();
  for (const bind of value.binds) {
    const source = bind.source.trim();
    const target = bind.target.trim();
    if (sources.has(source)) return `宿主机目录 ${source} 重复`;
    if (targets.has(target)) return `容器内路径 ${target} 重复`;
    sources.add(source);
    targets.add(target);
  }
  return "";
}
