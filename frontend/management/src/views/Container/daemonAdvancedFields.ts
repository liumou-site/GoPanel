/**
 * Docker 高级配置（存储驱动 / 地址池 / ulimit）的取值与校验。
 *
 * 与 daemonConfigForm.ts 同一路数：ConfigRuntimeFields 负责布局，这里负责
 * 「跨字段约束」和「候选怎么来的」。这些规则要同时读几个值，塞在 JSX 里只会
 * 把组件撑长，也不好单独验证。
 */
import type { RuleRender } from "antd/es/form";
import type { DockerDaemonStatus } from "@/types/container/response";
import { isIPv4 } from "@/utils/netLiteral";

/**
 * 存储驱动候选（后端按数据目录所在文件系统下发）。
 *
 * 不在这里写死一份清单：ext4 上给不给 btrfs，只有探测到挂载的人才说得对。
 * 后端没识别出文件系统时（detected=false）返回空列表，界面**不列候选也不拦**，
 * 用输入框让用户自己填 —— 猜一个文件系统出来比留白更糟。
 *
 * 当前值不在候选里（如历史配置写了 devicemapper）时补进去，否则 antd 的
 * Select 会把它显示成空白，用户会以为「我的配置丢了」。
 */
export function storageDriverOptions(
  status?: DockerDaemonStatus | null,
  current?: string,
): { value: string; label: string }[] {
  const capability = status?.storage_capability;
  if (!capability?.detected) return [];
  const options = capability.supported.map((driver) => ({
    value: driver.name,
    label: driver.recommended
      ? `${driver.label}（推荐）`
      : driver.note
        ? `${driver.label} — ${driver.note}`
        : driver.label,
  }));
  if (current && !options.some((opt) => opt.value === current)) {
    options.push({ value: current, label: `${current}（当前配置）` });
  }
  return options;
}

/**
 * 存储驱动字段下方的说明。
 *
 * 两种时候要多说一句：
 *   · 用户刚把数据根目录改到别处 —— 候选还没跟着变（要等下次状态刷新），
 *     不说清楚的话，「为什么改完路径候选没变」就成了一个无解的问题；
 *   · 后端没识别出文件系统 —— 候选为空、退回输入框，得让用户知道原因。
 */
export function storageDriverNote(
  status: DockerDaemonStatus | null | undefined,
  dataRoot: string,
  probedRoot?: string,
): string | undefined {
  const capability = status?.storage_capability;
  const configured = dataRoot.trim();
  if (
    capability?.detected &&
    configured &&
    probedRoot &&
    configured !== probedRoot
  ) {
    return `数据根目录已改为 ${configured}，保存并刷新状态后会按新目录所在文件系统重新列出候选驱动`;
  }
  return capability?.note || undefined;
}

/** 网段校验：留空放行，填了必须是 地址/前缀 形式的 IPv4 网段 */
export function ipv4CidrRule(_rule: unknown, value: string | undefined) {
  const text = (value ?? "").trim();
  if (!text) return Promise.resolve();
  const [addr, bits] = text.split("/");
  if (!isIPv4(addr) || Number(bits) < 0 || Number(bits) > 32) {
    return Promise.reject(
      new Error("请输入合法的 IPv4 网段，例如 10.20.0.0/16"),
    );
  }
  return Promise.resolve();
}

/** bip 校验：地址/前缀 或单地址（Docker 允许不带前缀） */
export function bipRule(_rule: unknown, value: string | undefined) {
  const text = (value ?? "").trim();
  if (!text) return Promise.resolve();
  const [addr, bits] = text.split("/");
  if (
    !isIPv4(addr) ||
    (bits !== undefined && (Number(bits) < 0 || Number(bits) > 32))
  ) {
    return Promise.reject(
      new Error("请输入合法的 IPv4 地址，例如 172.17.0.1/16"),
    );
  }
  return Promise.resolve();
}

/**
 * 地址池与 bip 互斥校验（跨字段）。
 *
 * 这两项都在配「容器网络从哪段地址取 IP」：同时写进 daemon.json 时行为随
 * Docker 版本而异（有的 bip 压过地址池，有的直接报冲突）。后端已经在写盘前
 * 拦截，前端这里再拦一道是为了**把错误落在具体字段上**，而不是等提交后
 * 收到一句 400 —— 提交被拦下的位置越靠近输入，改起来越省事。
 *
 * 用 antd 的「函数式 rule」拿 getFieldValue（而不是 useFormInstance 钩子）：
 * 规则在表单实例上下文里求值，既拿到另一个字段的值，也不必把这些规则挤进组件体。
 */
export function poolConflictRule(
  otherField: "default-address-pool" | "bip",
): RuleRender {
  return (form) => ({
    validator(_rule, value) {
      const text = String(value ?? "").trim();
      const other = String(form.getFieldValue(otherField) ?? "").trim();
      if (text && other) {
        return Promise.reject(new Error("默认地址池与 bip 互斥，只能配置一个"));
      }
      return Promise.resolve();
    },
  });
}

/** ulimit 取值校验：数字或 软限制/硬限制 */
export function ulimitRule(_rule: unknown, value: string | undefined) {
  const text = (value ?? "").trim();
  if (!text) return Promise.resolve();
  if (!/^\d+(\/\d+)?$/.test(text)) {
    return Promise.reject(
      new Error("请输入数字或 软限制/硬限制，例如 65535 或 1024/65535"),
    );
  }
  return Promise.resolve();
}
