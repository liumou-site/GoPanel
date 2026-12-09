/**
 * 编排项目 → 文件管理跳转
 *
 * 编排目录的绝对路径由后端从 compose 标签解析（compose_dir_host），
 * 再经 /manager/file/locate 换算为「相对文件管理根目录」的路径，
 * 最终打开 /manager/file?path=<相对路径> 并定位到该目录。
 *
 * 目录不在文件管理范围内（locate 返回 400）时提示原因，不跳转。
 */
import { useCallback } from "react";
import { message } from "antd";
import { getDockerComposeDirHost } from "@/api/container_compose";
import { locateFile } from "@/api/file";
import { reportError } from "@/utils/error";

export function useComposeFileJump() {
  return useCallback(async (project: string, endpoint?: string) => {
    try {
      const { dir } = await getDockerComposeDirHost(project, endpoint);
      if (!dir) {
        message.warning("未找到该编排项目的配置文件目录");
        return;
      }
      const { path } = await locateFile(dir);
      const query = path ? `?path=${encodeURIComponent(path)}` : "";
      window.open(
        `${import.meta.env.BASE_URL}#/manager/file${query}`,
        "_blank",
      );
    } catch (e) {
      message.error(reportError(e, "跳转文件管理失败"));
    }
  }, []);
}
