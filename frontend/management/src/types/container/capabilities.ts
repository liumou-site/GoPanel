/** 容器引擎能力矩阵（与后端 model/container/capabilities.go 对齐） */

export interface ContainerEngineFeature {
  enabled: boolean;
  reason?: string;
}

export interface ContainerEngineCapabilities {
  kind: string;
  label: string;
  endpoint: string;
  owner?: string;
  reachable: boolean;
  message?: string;
  version?: string;
  api_version?: string;
  storage_driver?: string;
  rootless: boolean;
  cgroup_version?: string;
  security_options?: string[];
  features: Record<string, ContainerEngineFeature>;
  warnings?: string[];
}
