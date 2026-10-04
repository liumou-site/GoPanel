/**
 * 已安装应用 → 文件管理 跳转共享逻辑（卡片与详情弹窗复用）。
 *
 * 绝对路径先经后端 locate 反向换算为「相对文件管理根目录」的路径再跳转；
 * 工作目录可能落在文件管理根目录之外（如系统级中间件配置目录），此时后端
 * 返回 400「越界」——属预期情况而非故障：给出可复制的绝对路径与原因，
 * 而不是只弹一句报错。
 */
import { message } from "antd";
import { locateFile } from "@/api/file";
import { reportError } from "@/utils/error";

/** 跳转文件管理并定位到工作目录（absOrRel 支持绝对路径与相对路径）。 */
export async function openWorkDirInFileManager(
  absOrRel: string,
): Promise<void> {
  if (!absOrRel) {
    message.warning("该安装记录没有工作目录信息");
    return;
  }
  try {
    const { path } = await locateFile(absOrRel);
    const query = path ? `?path=${encodeURIComponent(path)}` : "";
    window.open(
      `${import.meta.env.BASE_URL}#/manager/file${query}`,
      "_blank",
      "noopener",
    );
  } catch (e) {
    const reason = reportError(e, "跳转文件管理失败");
    message.warning(
      `该目录不在文件管理范围内，可在服务器上直接访问：${absOrRel}（${reason}）`,
      8,
    );
  }
}
