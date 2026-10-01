/// <reference types="vite/client" />

/** 构建期环境变量（见 .env.example） */
interface ImportMetaEnv {
  /** 部署基路径，默认 `/`；子路径部署时如 `/admin/` */
  readonly BASE_URL: string;
  /** 开发环境后端代理目标 */
  readonly VITE_API_PROXY_TARGET?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}

declare module "*.css" {
  const content: Record<string, string>;
  export default content;
}

declare module "*.module.css" {
  const content: Record<string, string>;
  export default content;
}
