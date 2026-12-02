/** 容器 / 镜像列表共用的引擎归属筛选项。 */
export const DOCKER_ENGINE_FILTER_OPTIONS = [
  { value: "", label: "全部引擎" },
  { value: "docker", label: "Docker" },
  { value: "kiri", label: "Kiri" },
  { value: "podman", label: "Podman" },
  { value: "nerdctl", label: "nerdctl" },
];

/** 容器列表额外包含 LXC（其镜像由独立镜像页处理）。 */
export const CONTAINER_ENGINE_FILTER_OPTIONS = [
  ...DOCKER_ENGINE_FILTER_OPTIONS,
  { value: "lxc", label: "LXC" },
];
