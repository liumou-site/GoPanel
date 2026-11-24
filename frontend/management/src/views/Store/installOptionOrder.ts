/**
 * 安装参数顺序：把渠道镜像模板引用到的参数（镜像源）排到「安装版本」之前，
 * 用户先选源、再看该源下可选的版本，避免版本列表来自初始源。
 */
import type { StoreOption } from "@/types/store/options";

/** 渠道镜像模板里引用的参数名（${NAME}） */
function imageOptionNames(template: string): Set<string> {
  const names = new Set<string>();
  const refs = template.match(/\$\{[A-Za-z_][A-Za-z0-9_]*\}/g) || [];
  for (const ref of refs) {
    names.add(ref.slice(2, -1));
  }
  return names;
}

/** 拆分镜像源参数与其余参数（保持各自原有顺序） */
export function splitImageOptions(
  options: StoreOption[],
  imageTemplate: string,
) {
  const names = imageOptionNames(imageTemplate);
  const image: StoreOption[] = [];
  const rest: StoreOption[] = [];
  for (const option of options) {
    const isImage =
      names.has(option.name) ||
      names.has(option.key) ||
      option.label.includes("镜像源");
    (isImage ? image : rest).push(option);
  }
  return { image, rest };
}
