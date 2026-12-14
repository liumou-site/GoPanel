/** LXC 快照类型（与后端 model/container/lxc_snapshot.go 对齐） */
export interface LXCSnapshot {
  name: string;
  created_at?: string;
  comment?: string;
}
