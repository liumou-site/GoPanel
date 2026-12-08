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
