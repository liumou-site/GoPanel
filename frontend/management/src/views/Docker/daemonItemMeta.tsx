/**
 * Docker 守护进程配置项元数据：每个配置项的「作用」与「示例值」。
 *
 * 集中成一份的动机：此前各字段的说明散落（有的只有 tooltip 一句话、有的
 * 连 tooltip 都没有、示例值混在 placeholder 里时有时无），同一页面口径不一。
 * 这里统一给出「作用（含约束）+ 示例值」，itemTip 渲染成 antd Form.Item
 * 的 tooltip（作用在上、示例值等宽展示在下），三个字段组件共用。
 */
import type { ReactNode } from "react";

/** 一个配置项的说明 */
export interface DaemonItemMeta {
  /** 作用（含互斥 / 启动约束等必须知道的事实） */
  desc: string;
  /** 示例值（可复制进输入框的形态） */
  example?: string;
}

/** 配置项元数据表（键与 Form 字段名一致） */
export const daemonItemMeta: Record<string, DaemonItemMeta> = {
  "registry-mirrors": {
    desc: "镜像加速：拉取镜像时优先经过的加速服务，按行序依次尝试；留空表示取消加速，结尾斜杠会自动忽略",
    example: "https://docker.1ms.run（每行一个）",
  },
  "cgroup-driver": {
    desc: "容器 cgroup 管理方式：systemd 与宿主 init 一致（推荐），cgroupfs 为传统方式；改错可能导致容器无法启动",
    example: "systemd",
  },
  "log-max-size": {
    desc: "单个容器日志文件的最大体积，超过后滚动切割；支持 k / m / g 单位",
    example: "10m",
  },
  "log-max-file": {
    desc: "每个容器保留的日志文件份数，超出后删除最旧的",
    example: "3",
  },
  iptables: {
    desc: "允许 dockerd 自动维护防火墙规则（端口映射 / NAT）；关闭后需自行管理容器网络规则",
    example: "开启",
  },
  "live-restore": {
    desc: "Docker 守护进程停止或崩溃时保持容器继续运行（升级 daemon 不停业务）",
    example: "开启",
  },
  "data-root": {
    desc: "Docker 镜像 / 容器 / 卷的存储根目录；它所在文件系统决定可用的存储驱动",
    example: "/var/lib/docker",
  },
  "storage-driver": {
    desc: "镜像层存储实现，候选按数据根目录所在文件系统收窄（ext4 → overlay2）；与文件系统不匹配时 dockerd 拒绝启动",
    example: "overlay2",
  },
  "default-address-pool": {
    desc: "新建容器网络统一从这里分配地址段；与 bip（默认网桥地址）二选一，同时填写会被拦下",
    example: "10.20.0.0/16",
  },
  "default-address-pool-size": {
    desc: "每个容器网络从地址池切出的子网前缀长度，需大于地址池自身前缀",
    example: "24",
  },
  bip: {
    desc: "直接指定默认 bridge 网络的网关地址；与默认地址池二选一",
    example: "172.17.0.1/16",
  },
  "max-concurrent-downloads": {
    desc: "镜像拉取时分层最大并行下载数，可调 1~32；实测 8~16 提速明显，超过 16 收益趋零（占用更多带宽）",
    example: "8",
  },
  "max-concurrent-uploads": {
    desc: "镜像推送时分层最大并行上传数",
    example: "5",
  },
  "ulimit-nofile": {
    desc: "容器默认文件句柄上限（nofile），可写单值（硬=软）或 软/硬 两段",
    example: "1024/65535",
  },
  "ulimit-nproc": {
    desc: "容器默认进程数上限（nproc），写法同 nofile",
    example: "4096/65535",
  },
  ipv6: {
    desc: "默认 bridge 网络启用 IPv6（旧字段）；开启时必须同时填写 IPv6 地址池，否则 Docker 无法启动",
    example: "开启",
  },
  "enable-ipv6": {
    desc: "新建网络默认启用 IPv6；不勾选时跟随上面的 IPv6 开关",
    example: "开启",
  },
  ip6tables: {
    desc: "由 ip6tables 下发 IPv6 的 NAT 与网络隔离规则（Docker 27 起默认开启；26 上需同时开启试验特性）",
    example: "开启",
  },
  "fixed-cidr-v6": {
    desc: "固定分配给默认 bridge 网络的 IPv6 网段；开启 IPv6 时必填，留空会导致 Docker 无法启动",
    example: "fd00:abcd::/64",
  },
  experimental: {
    desc: "试验特性总开关；Docker 27 起 IPv6 / ip6tables 不再依赖它，27 上已废弃但仍可勾选",
    example: "关闭",
  },
};

/**
 * 渲染配置项 tooltip：作用在上、示例值（等宽、可对照输入）在下。
 * extra 追加动态说明（如按引擎版本的差异提示），拼在作用之后。
 */
export function itemTip(key: string, extra?: ReactNode): ReactNode {
  const meta = daemonItemMeta[key];
  if (!meta) return undefined;
  return (
    <div style={{ maxWidth: 320 }}>
      <div>
        {meta.desc}
        {extra ? <div style={{ marginTop: 4 }}>{extra}</div> : null}
      </div>
      {meta.example ? (
        <div style={{ marginTop: 4, opacity: 0.75, fontSize: 12 }}>
          示例值：
          <code
            style={{
              fontFamily: "var(--font-family-code, monospace)",
              background: "var(--code-bg)",
              padding: "1px 4px",
              borderRadius: 3,
            }}
          >
            {meta.example}
          </code>
        </div>
      ) : null}
    </div>
  );
}
