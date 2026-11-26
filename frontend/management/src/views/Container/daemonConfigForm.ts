import type { DockerDaemonConfig } from "@/types/container/response";

/**
 * Docker 配置表单的取值转换与文案。
 *
 * 单独成文件：ConfigTab 负责布局，这里负责「表单里那串文本 ↔ daemon.json
 * 的字段」怎么换算。转换规则（ulimit 两行合一、空串不写进配置）是纯逻辑，
 * 放组件里会被 JSX 淹没，也不好单独验证。
 */

/** 对照表上方的说明：明确「配置值」与「生效值」各是什么 */
export const STATUS_TABLE_NOTE =
  "「当前配置值」是 daemon.json 里写的内容，「当前生效值」是 Docker 引擎此刻真正在用的值。两者不一致的项需要重启 Docker 才会生效。";

/**
 * 把表单里的 ulimit 输入整理成 daemon.json 的 default-ulimits。
 *
 * 只收面板提供输入框的两项：nofile / nproc 是容器最常见、也最需要抬高的
 * 两个限制；其余项保留原样不覆盖（用户的既有配置不该因为面板没提供输入框
 * 就被清掉）—— 因此这里只在有输入时返回对象，全空时返回 undefined，
 * 由后端决定是否保留原有字段。
 */
export function ulimitsPayload(
  values: DaemonFormValues,
): Record<string, string> | undefined {
  const limits: Record<string, string> = {};
  const nofile = values["ulimit-nofile"]?.trim();
  const nproc = values["ulimit-nproc"]?.trim();
  if (nofile) limits.nofile = nofile;
  if (nproc) limits.nproc = nproc;
  return Object.keys(limits).length > 0 ? limits : undefined;
}

/** 表单取值（字段名与 Form.Item 的 name 一致） */
export interface DaemonFormValues {
  "registry-mirrors"?: string;
  "cgroup-driver"?: string;
  iptables?: boolean;
  "live-restore"?: boolean;
  "log-max-size"?: string;
  "log-max-file"?: number;
  "data-root"?: string;
  ipv6?: boolean;
  "enable-ipv6"?: boolean;
  ip6tables?: boolean;
  "fixed-cidr-v6"?: string;
  experimental?: boolean;
  "storage-driver"?: string;
  "default-address-pool"?: string;
  "default-address-pool-size"?: number;
  bip?: string;
  "max-concurrent-downloads"?: number;
  "max-concurrent-uploads"?: number;
  "ulimit-nofile"?: string;
  "ulimit-nproc"?: string;
}

/**
 * 表单取值 → 保存请求体。
 *
 * 三条收口规则都写在这里，不让它们散在组件的 JSX 旁边：
 *   · 镜像加速按行拆分、去空行（文本框是「一行一个」的输入方式）；
 *   · 未开启 IPv6 时丢弃它的三个附属字段（后端也会丢，这里先丢一次是为了
 *     让「保存了什么」在代码里就能读出来）；
 *   · 空串一律转 undefined —— 后端据此从 daemon.json 里删键，
 *     而不是写一个空字符串进去。
 */
export function buildSavePayload(values: DaemonFormValues): DockerDaemonConfig {
  return {
    "registry-mirrors": mirrorsPayload(values["registry-mirrors"]),
    "cgroup-driver": values["cgroup-driver"] ?? "",
    iptables: values.iptables === true,
    "live-restore": values["live-restore"] === true,
    "log-max-size": values["log-max-size"],
    "log-max-file": values["log-max-file"],
    "data-root": optionalText(values["data-root"]),
    ipv6: values.ipv6 === true,
    "enable-ipv6": values.ipv6 === true && values["enable-ipv6"] === true,
    ip6tables: values.ipv6 === true && values.ip6tables === true,
    "fixed-cidr-v6": values.ipv6
      ? optionalText(values["fixed-cidr-v6"])
      : undefined,
    experimental: values.experimental === true,
    "storage-driver": optionalText(values["storage-driver"]),
    "default-address-pool": optionalText(values["default-address-pool"]),
    "default-address-pool-size": values["default-address-pool"]
      ? values["default-address-pool-size"] || undefined
      : undefined,
    bip: optionalText(values.bip),
    "max-concurrent-downloads": values["max-concurrent-downloads"] || undefined,
    "max-concurrent-uploads": values["max-concurrent-uploads"] || undefined,
    "default-ulimits": ulimitsPayload(values),
  };
}

/** 空串 / 纯空白一律转 undefined（后端据此删键，不在 daemon.json 留空字段） */
function optionalText(value?: string): string | undefined {
  const text = value?.trim();
  return text ? text : undefined;
}

/**
 * 归一化单个镜像加速地址：裁剪空白、去掉结尾斜杠。
 *
 * 结尾斜杠不改变语义（`https://x.com` 与 `https://x.com/` 是同一个源），
 * 统一去掉后再保存与比对，避免只差一个斜杠就被判成「未生效」。
 * scheme / host 小写；path 原样保留（部分加速源以路径区分）。
 */
export function normalizeMirror(raw: string): string {
  const text = raw.trim();
  if (!text) return "";
  try {
    const url = new URL(text);
    url.hash = "";
    url.search = "";
    return `${url.protocol}//${url.host}${url.pathname}`.replace(/\/+$/, "");
  } catch {
    return text.replace(/\/+$/, "");
  }
}

/**
 * 把镜像加速文本框整理成 daemon.json 的 registry-mirrors。
 *
 * 三条收口：按行拆分、去空行、按归一化后的地址去重（重复项不加速，
 * 只让配置更难读）。顺序保留输入顺序 —— 它即探测顺序。
 */
export function mirrorsPayload(value?: string): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const line of (value ?? "").split("\n")) {
    const item = normalizeMirror(line);
    if (!item || seen.has(item)) continue;
    seen.add(item);
    out.push(item);
  }
  return out;
}

/**
 * 校验镜像加速输入：地址格式 + 重复项。
 *
 * 与前端的「就地去重」互补：去重让重复项不至于落盘，但静默吞掉用户的输入
 * 会让人以为保存失败；这里明确报错，让他知道哪两行撞了。
 */
export function mirrorsRule(_rule: unknown, value?: string) {
  const lines = (value ?? "")
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean);
  const seen = new Map<string, string>();
  for (const line of lines) {
    if (!/^https?:\/\//i.test(line)) {
      return Promise.reject(
        new Error(`镜像加速地址需以 http:// 或 https:// 开头：${line}`),
      );
    }
    const item = normalizeMirror(line);
    if (seen.has(item)) {
      return Promise.reject(
        new Error(
          `镜像加速地址重复：${seen.get(item)} 与 ${line} 指向同一个源`,
        ),
      );
    }
    seen.set(item, line);
  }
  return Promise.resolve();
}
