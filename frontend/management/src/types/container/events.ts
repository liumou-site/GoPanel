/** Docker Engine 事件（最近窗口） */
export interface ContainerEngineEvent {
  time: number;
  time_nano: number;
  type: string;
  action: string;
  actor_id: string;
  actor_name: string;
  attributes?: Record<string, string>;
  engine?: string;
}
