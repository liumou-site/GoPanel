/** Docker 网络管理类型：创建 / 删除 / 连接 / 断开（ISSUE #93） */

/** 创建网络入参（IPv4 / IPv6 双栈） */
export interface DockerNetworkCreateInput {
  /** 网络名（必填，唯一） */
  name: string;
  /** 驱动（bridge/host/none/overlay/macvlan，默认 bridge） */
  driver?: string;
  /** 是否仅允许内部互联 */
  internal?: boolean;
  /** 是否启用 IPv4（未传=按 Docker 默认，即启用） */
  ipv4?: boolean;
  /** IPv4 子网 CIDR（可空=自动分配） */
  ipv4_subnet?: string;
  /** IPv4 网关（可空） */
  ipv4_gateway?: string;
  /** 是否启用 IPv6（未传=不启用） */
  ipv6?: boolean;
  /** IPv6 子网 CIDR（可空=自动分配） */
  ipv6_subnet?: string;
  /** IPv6 网关（可空） */
  ipv6_gateway?: string;
  /** 驱动选项（KEY=VALUE） */
  options?: { key: string; value: string }[];
  /** 标签（KEY=VALUE） */
  labels?: { key: string; value: string }[];
  /** 目标引擎端点；留空为默认引擎 */
  endpoint?: string;
}

/** 创建网络结果 */
export interface DockerNetworkCreateResult {
  /** 新建网络 ID */
  id: string;
  /** 网络名 */
  name: string;
  /** Docker 返回的告警 */
  warning: string[];
}

/** 连接容器到网络入参 */
export interface DockerNetworkConnectInput {
  /** 容器名或 ID（必填） */
  container: string;
  /** 指定 IPv4（可空=自动分配） */
  ipv4_address?: string;
  /** 指定 IPv6（可空=自动分配） */
  ipv6_address?: string;
  /** 网络内别名 */
  aliases?: string[];
}

/** 更新网络入参（未传的字段保持原值） */
export interface DockerNetworkUpdateInput {
  /** 是否启用 IPv4 */
  ipv4?: boolean;
  /** 是否启用 IPv6 */
  ipv6?: boolean;
  /** IPv4 子网 CIDR（空串=改回自动分配） */
  ipv4_subnet?: string;
  /** IPv4 网关 */
  ipv4_gateway?: string;
  /** IPv6 子网 CIDR（空串=改回自动分配） */
  ipv6_subnet?: string;
  /** IPv6 网关 */
  ipv6_gateway?: string;
  /** 是否仅允许内部互联 */
  internal?: boolean;
  /** 驱动选项（整组替换） */
  options?: { key: string; value: string }[];
  /** 标签（整组替换） */
  labels?: { key: string; value: string }[];
  /** 改子网会重建网络并断开已接入容器，须显式确认 */
  force?: boolean;
}

/** 更新网络结果 */
export interface DockerNetworkUpdateResult {
  /** 更新后的网络 ID（重建后与原先不同） */
  id: string;
  /** 网络名（不变） */
  name: string;
  /** 更新后是否启用 IPv4 */
  ipv4: boolean;
  /** 更新后是否启用 IPv6 */
  ipv6: boolean;
  /** 是否有实际改动 */
  changed: boolean;
  /** 是否已重建 */
  recreated: boolean;
  /** Docker 返回的告警 */
  warning: string[];
}
