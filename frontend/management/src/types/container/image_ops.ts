/** 镜像构建与漏洞扫描请求类型（与后端 model/container/image_build.go 对齐） */

export interface ImageBuildArg {
  key: string;
  value: string;
}

export interface ImageBuildOptions {
  /** 目标引擎端点，留空为当前默认引擎 */
  endpoint?: string;
  /** 宿主机构建上下文绝对目录 */
  context_path: string;
  /** 相对上下文目录的 Dockerfile 路径，默认 Dockerfile */
  dockerfile?: string;
  /** 构建后的镜像标签，至少一个 */
  tags: string[];
  /** --build-arg 键值对 */
  build_args?: ImageBuildArg[];
  /** 禁用构建缓存 */
  no_cache?: boolean;
  /** 构建前拉取最新基础镜像 */
  pull?: boolean;
  /** 多阶段构建目标阶段 */
  target?: string;
}

export interface ImageScanOptions {
  /** 镜像引用 */
  image: string;
  /** 目标引擎端点，留空为当前默认引擎 */
  endpoint?: string;
  /** 关注的漏洞等级，默认 CRITICAL/HIGH/MEDIUM */
  severities?: string[];
}
