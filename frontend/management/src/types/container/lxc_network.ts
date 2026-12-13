/** LXC 网络视图类型：宿主机桥接口。 */

/** 宿主机桥接口（LXC 容器的“网络”就是桥，只读展示）。 */
export interface LXCBridgeItem {
  /** 桥接口名（vmbr0 / lxcbr0 / br0） */
  name: string;
  /** 桥 MAC 地址 */
  mac: string;
  /** 最大传输单元 */
  mtu: number;
  /** 运行状态（up / down / unknown） */
  state: string;
  /** 桥上的 IPv4 地址（CIDR） */
  ipv4: string[];
  /** 接在该桥上的容器数 */
  container_count: number;
  /** 接在该桥上的容器名 */
  containers: string[];
  /** 是否承载默认路由（创建容器时推荐使用） */
  default_route: boolean;
  /** 引擎类型（lxc） */
  engine?: string;
  /** 端点所属宿主用户 */
  owner?: string;
  /** 引擎端点 */
  endpoint?: string;
}

/** 宿主机网卡 / 桥接口（创建容器时选择接入点）。 */
export interface LXCHostInterfaceItem {
  /** 网卡名（lxcbr0 / enp4s3） */
  name: string;
  /** bridge 走 veth；physical 走 macvlan */
  kind: "bridge" | "physical";
  mac: string;
  mtu: number;
  state: string;
  ipv4: string[];
  container_count: number;
  containers: string[];
  default_route: boolean;
  /** 是否为推荐接入点 */
  recommended: boolean;
  engine?: string;
  owner?: string;
  endpoint?: string;
}

/** 创建 / 修复 LXC 网络的参数 */
export interface LXCNetworkOptions {
  bridge?: string;
  /** 桥地址，IPv4 CIDR，如 10.0.3.1/24 */
  gateway?: string;
  dhcp_start?: string;
  dhcp_end?: string;
  /** DHCP 下发的 DNS，逗号分隔；空则后端自动选择 */
  nameserver?: string;
  /** 出站网卡，仅用于展示 */
  uplink?: string;
}

/** LXC 网络自检结果 */
export interface LXCNetworkStatus {
  bridge: string;
  exists: boolean;
  state: string;
  ipv4: string[];
  ip_forward: boolean;
  dhcp: boolean;
  forward: boolean;
  nat: boolean;
  ready: boolean;
  issues?: string[];
  actions?: string[];
}
