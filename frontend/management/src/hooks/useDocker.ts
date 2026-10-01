/** Docker 系统信息：引擎版本 / 容器与镜像统计 */

import { useEffect, useState } from "react";
import { getDockerInfo } from "@/api/docker";
import type { DockerSystemInfo } from "@/types/docker/response";

export function useDockerInfo() {
  const [info, setInfo] = useState<DockerSystemInfo | null>(null);

  useEffect(() => {
    getDockerInfo()
      .then(setInfo)
      .catch(() => setInfo(null));
  }, []);

  return info;
}
