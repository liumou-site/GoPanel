/** 容器健康自愈策略（与后端 model/container/container_heal.go 对齐） */
export interface ContainerHealPolicy {
  container_id: string;
  endpoint?: string;
  enabled: boolean;
  max_restarts: number;
  window_minutes: number;
  updated_at?: number;
}
