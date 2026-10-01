/** 文件管理 API（浏览 / 读写 / 上传下载 / 压缩解压 / 权限） */

import { request, requestBlob } from "@/api/client";
import type {
  FileBatchResult,
  FileContentView,
  FileDirView,
  FileLocateResult,
  FileRootInfo,
  FileTargetResult,
  FileUsage,
} from "@/types/file";

/** 文件管理根目录信息 */
export function getFileRootInfo() {
  return request<FileRootInfo>({ url: "/manager/file/info", method: "GET" });
}

/** 目录浏览参数 */
export interface FileListQuery {
  /** 上行参数：目标目录相对路径，可选 */
  path?: string;
  /** 上行参数：名称关键字，可选 */
  keyword?: string;
  /** 上行参数：排序字段，可选 */
  sort_by?: string;
  /** 上行参数：是否降序，可选 */
  desc?: boolean;
  /** 上行参数：是否显示隐藏文件，可选 */
  show_hidden?: boolean;
}

/** 目录浏览 */
export function listFiles(params: FileListQuery) {
  return request<FileDirView>({
    url: "/manager/file/list",
    method: "GET",
    params,
  });
}

/** 读取文本文件内容 */
export function readFileContent(path: string) {
  return request<FileContentView>({
    url: "/manager/file/content",
    method: "GET",
    params: { path },
  });
}

/** 保存文本文件内容 */
export function saveFileContent(path: string, content: string) {
  return request<FileTargetResult>({
    url: "/manager/file/content",
    method: "PUT",
    data: { path, content },
  });
}

/** 目录容量统计 */
export function getFileUsage(path: string) {
  return request<FileUsage>({
    url: "/manager/file/usage",
    method: "GET",
    params: { path },
  });
}

/** 把宿主机绝对路径定位为文件管理相对路径（编排页跳转用） */
export function locateFile(abs: string) {
  return request<FileLocateResult>({
    url: "/manager/file/locate",
    method: "GET",
    params: { abs },
  });
}

/** 新建目录 */
export function createDir(path: string) {
  return request<FileTargetResult>({
    url: "/manager/file/mkdir",
    method: "POST",
    data: { path },
  });
}

/** 新建空文件 */
export function createFile(path: string) {
  return request<FileTargetResult>({
    url: "/manager/file/create",
    method: "POST",
    data: { path },
  });
}

/** 重命名 */
export function renameFile(path: string, name: string) {
  return request<FileTargetResult>({
    url: "/manager/file/rename",
    method: "POST",
    data: { path, name },
  });
}

/** 批量删除 */
export function deleteFiles(paths: string[]) {
  return request<FileBatchResult>({
    url: "/manager/file/delete",
    method: "POST",
    data: { paths },
  });
}

/** 批量复制 */
export function copyFiles(paths: string[], target: string, overwrite = false) {
  return request<FileBatchResult>({
    url: "/manager/file/copy",
    method: "POST",
    data: { paths, target, overwrite },
  });
}

/** 批量移动 */
export function moveFiles(paths: string[], target: string, overwrite = false) {
  return request<FileBatchResult>({
    url: "/manager/file/move",
    method: "POST",
    data: { paths, target, overwrite },
  });
}

/** 压缩 */
export function compressFiles(
  paths: string[],
  name: string,
  format: string,
  target = "",
) {
  return request<FileTargetResult>({
    url: "/manager/file/compress",
    method: "POST",
    data: { paths, name, format, target },
  });
}

/** 解压 */
export function extractFile(path: string, target = "") {
  return request<FileTargetResult>({
    url: "/manager/file/extract",
    method: "POST",
    data: { path, target },
  });
}

/** 修改权限 */
export function chmodFiles(paths: string[], mode: string, recursive = false) {
  return request<FileBatchResult>({
    url: "/manager/file/chmod",
    method: "POST",
    data: { paths, mode, recursive },
  });
}

/** 上传文件（overwrite=false 时目标存在会报错；append=true 用于分片续传） */
export function uploadFile(
  /** 文件内容（分片上传时为 Blob 切片，名称经 options.name 传递） */
  file: Blob,
  dir: string,
  options: { overwrite?: boolean; append?: boolean; name?: string } = {},
) {
  const form = new FormData();
  form.append(
    "file",
    file,
    options.name ?? (file instanceof File ? file.name : "upload.bin"),
  );
  form.append("dir", dir);
  form.append(
    "name",
    options.name ?? (file instanceof File ? file.name : "upload.bin"),
  );
  form.append("overwrite", options.overwrite ? "1" : "0");
  form.append("append", options.append ? "1" : "0");
  return request<FileTargetResult>({
    url: "/manager/file/upload",
    method: "POST",
    data: form,
    headers: { "Content-Type": "multipart/form-data" },
  });
}

/** 下载单个文件 */
export function downloadFile(path: string) {
  return requestBlob({
    url: "/manager/file/download",
    method: "GET",
    params: { path },
    responseType: "blob",
  });
}

/** 打包下载（目录 / 多选） */
export function downloadArchive(paths: string[]) {
  return requestBlob({
    url: "/manager/file/archive",
    method: "GET",
    params: { paths: paths.join(",") },
    responseType: "blob",
  });
}
