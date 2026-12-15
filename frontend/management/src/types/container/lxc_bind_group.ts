/** LXC 宿主机目录绑定组类型。 */
import type { LXCBindMount } from "@/types/container/lxc_image";

/** 一套可复用的绑定配置。 */
export interface LXCBindGroup {
  id: number;
  name: string;
  description?: string;
  binds: LXCBindMount[];
  created_at: string;
  updated_at: string;
}

/** 新建 / 更新绑定组参数。 */
export interface LXCBindGroupSaveOptions {
  id?: number;
  name: string;
  description?: string;
  binds: LXCBindMount[];
}

/** 应用绑定组到容器的结果。 */
export interface LXCBindGroupApplyResult {
  name: string;
  group_id: number;
  group_name: string;
  added: LXCBindMount[];
  updated: LXCBindMount[];
  skipped: LXCBindMount[];
  restarted: boolean;
}

/** 绑定组应用的只读预览结果 */
export interface LXCBindGroupApplyPreviewResult {
  name: string;
  group_id: number;
  group_name: string;
  added: LXCBindMount[];
  updated: LXCBindMount[];
  skipped: LXCBindMount[];
  remove_sources: string[];
  would_change: boolean;
  would_restart: boolean;
}
