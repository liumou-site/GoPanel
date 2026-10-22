/**
 * 文件管理操作：把 API 调用 + 结果提示 + 批量结果汇总收口到一处。
 *
 * 之所以独立成文件：index.tsx 只负责「状态 + 组件装配」，
 * 操作语义（成功提示文案、批量失败清单拼接）集中在此，便于复用与测试。
 */
import { message } from "antd";
import {
  chmodFiles,
  compressFiles,
  copyFiles,
  createDir,
  createFile,
  deleteFiles,
  downloadArchive,
  downloadFile,
  extractFile,
  moveFiles,
  renameFile,
  uploadFile,
} from "@/api/file";
import { downloadBlob } from "@/utils/format";

/** 分片上传阈值与切片大小（后端单次上限 2GB，64MB 一片平衡请求数与失败重传成本） */
const uploadChunkSize = 64 * 1024 * 1024;
import { reportError } from "@/utils/error";
import type { FileBatchResult, FileEntry } from "@/types/file";

/** 汇总批量操作结果并提示；全部失败时用 message.error，部分失败用 warning */
export function reportBatch(
  result: FileBatchResult | undefined,
  action: string,
): void {
  const ok = result?.succeeded?.length ?? 0;
  const failed = result?.failed ?? [];
  if (failed.length === 0) {
    message.success(`${action}成功（${ok} 项）`);
    return;
  }
  const detail = failed.join("；");
  if (ok === 0) {
    message.error(`${action}失败：${detail}`);
    return;
  }
  message.warning(
    `${action}部分成功：${ok} 项完成，失败 ${failed.length} 项（${detail}）`,
  );
}

/** 统一包装：捕获异常并提示，返回是否成功（失败时返回 false 供调用方决定是否刷新） */
async function run<T>(
  action: string,
  task: () => Promise<T>,
  onDone?: (result: T) => void,
): Promise<boolean> {
  try {
    const result = await task();
    onDone?.(result);
    return true;
  } catch (e) {
    message.error(reportError(e, action));
    return false;
  }
}

export const fileActions = {
  /** 新建目录 */
  mkdir(path: string) {
    return run(
      "新建目录",
      () => createDir(path),
      () => message.success("目录已创建"),
    );
  },

  /** 新建空文件 */
  createFile(path: string) {
    return run(
      "新建文件",
      () => createFile(path),
      () => message.success("文件已创建"),
    );
  },

  /** 重命名 */
  rename(path: string, name: string) {
    return run(
      "重命名",
      () => renameFile(path, name),
      () => message.success("已重命名"),
    );
  },

  /** 批量删除 */
  remove(paths: string[]) {
    return run(
      "删除",
      () => deleteFiles(paths),
      (r) => reportBatch(r, "删除"),
    );
  },

  /** 批量复制 */
  copy(paths: string[], target: string, overwrite: boolean) {
    return run(
      "复制",
      () => copyFiles(paths, target, overwrite),
      (r) => reportBatch(r, "复制"),
    );
  },

  /** 批量移动 */
  move(paths: string[], target: string, overwrite: boolean) {
    return run(
      "移动",
      () => moveFiles(paths, target, overwrite),
      (r) => reportBatch(r, "移动"),
    );
  },

  /** 压缩 */
  compress(paths: string[], name: string, format: string, target = "") {
    return run(
      "压缩",
      () => compressFiles(paths, name, format, target),
      (r) => message.success(`已生成 ${r?.name ?? name}`),
    );
  },

  /** 解压 */
  extract(path: string, target = "") {
    return run(
      "解压",
      () => extractFile(path, target),
      () => message.success("已解压"),
    );
  },

  /** 修改权限 */
  chmod(paths: string[], mode: string, recursive: boolean) {
    return run(
      "修改权限",
      () => chmodFiles(paths, mode, recursive),
      (r) => reportBatch(r, "修改权限"),
    );
  },

  /**
   * 上传单个文件（overwrite=false 时同名会报错并提示）。
   * 大文件自动切片分片上传：后端单次请求上限 2GB，超过阈值的文件按
   * uploadChunkSize 切片，首片按独占 / 覆盖写入（取决于 overwrite），
   * 后续分片 append 追加；中途失败重试时从第一片起整体重传
   * （首片必须能真正截断旧内容，否则重传结果会掺入上一次的残留尾块）。
   */
  async upload(file: File, dir: string, overwrite: boolean): Promise<boolean> {
    if (file.size <= uploadChunkSize) {
      return run("上传", () => uploadFile(file, dir, { overwrite }));
    }
    return run("上传", async () => {
      const chunks = Math.ceil(file.size / uploadChunkSize);
      for (let index = 0; index < chunks; index += 1) {
        const blob = file.slice(
          index * uploadChunkSize,
          (index + 1) * uploadChunkSize,
        );
        await uploadFile(blob, dir, {
          name: file.name,
          // 首片若同时带上覆盖标记，后端会按「追加」优先处理（append 先于
          // overwrite 判定），重传 / 二次上传时旧内容不会被截断，文件尾部
          // 会残留上一次的尾块而整体失真。首片因此只按调用方的覆盖意图走，
          // 追加只用于后续分片。
          overwrite: index === 0 ? overwrite : false,
          append: index > 0,
        });
      }
      return undefined;
    });
  },

  /** 下载：单个文件直下，多个 / 目录打包下载 */
  async download(entries: FileEntry[]): Promise<boolean> {
    if (entries.length === 0) {
      message.warning("请先选择要下载的文件或目录");
      return false;
    }
    if (entries.length === 1 && entries[0].kind !== "dir") {
      return run(
        "下载",
        () => downloadFile(entries[0].path),
        (blob) => downloadBlob(blob, entries[0].name),
      );
    }
    return run(
      "打包下载",
      () => downloadArchive(entries.map((e) => e.path)),
      (blob) => downloadBlob(blob, "gopanel-files.zip"),
    );
  },
};
