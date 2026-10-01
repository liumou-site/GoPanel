/** 登录背景（系统设置 → 登录背景）相关的下行数据结构 */

/** 背景来源：url=外链地址 / upload=面板本地上传 */
export type LoginBgSource = "url" | "upload";

/** 已保存的登录背景配置 */
export interface LoginBgSettings {
  /** 是否启用自定义登录背景 */
  enabled: boolean;
  /** 背景来源 */
  source: LoginBgSource;
  /** 外链地址（source=url 时有效） */
  url: string;
  /** 已上传文件在配置目录内的相对文件名（source=upload 时有效） */
  file: string;
  /** 表单区域遮罩浓度（0-100，越大背景越暗、文字越清晰） */
  mask: number;
  /** 最近一次修改时间（Unix 秒） */
  updated_at: number;
}

/** 登录背景状态视图（GET /manager/settings/login-bg） */
export interface LoginBgState {
  /** 已保存的配置 */
  settings: LoginBgSettings;
  /** 当前实际生效的图片地址（未启用/未配置时为空） */
  effective_url: string;
  /** 已上传文件名（source=upload 时非空） */
  file_name: string;
  /** 已上传文件大小（字节，未上传为 0） */
  file_size: number;
  /** 环境提示（文件缺失、配置不完整等） */
  warnings: string[];
}

/** 上传背景图的结果（含最新状态） */
export interface LoginBgUploadResult {
  /** 上传结果：文件名 / 体积 / 可渲染地址 */
  upload: {
    file_name: string;
    size: number;
    url: string;
  };
  /** 最新状态（上传即把来源切到 upload） */
  state: LoginBgState;
}
