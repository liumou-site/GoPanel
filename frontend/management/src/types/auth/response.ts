export interface LoginResult {
  /** 下行数据：登录成功后的访问令牌（Bearer token） */
  token: string;
  /** 下行数据：登录用户名，可选 */
  username?: string;
  /** 下行数据：展示名，可选 */
  name?: string;
}

export interface UserInfo {
  /** 下行数据：用户ID */
  id: number;
  /** 下行数据：登录用户名 */
  username: string;
  /** 下行数据：展示名 */
  name: string;
  /** 下行数据：手机号，可选 */
  mobile?: string;
  /** 下行数据：角色标识列表，可选 */
  roles?: string[];
  /** 下行数据：头像地址，可选 */
  avatar?: string;
}

/**
 * 验证码信息（后端 /auth/captcha 的 data 字段，大小写与后端一致）
 *
 * 后端同时下发多个字段，用途各不相同，勿混用：
 * - captchaID：验证码的唯一标识，登录时原样回传给后端校验
 * - captchaIdent：captchaID 在表单中使用的字段名（本项目为 captchaId），
 *   即登录请求体里的键名，供前端按字段名回传
 * - captchaURL：服务端生成的验证码图片地址（/captcha/<captchaID>.png），兼容旧调用方
 * - image：验证码图片的 base64 data URL（参考 dns-go 实现，默认类型验证码由服务端
 *   直接内嵌图片），存在时 <img> 直接渲染，无需再发起第二次图片请求
 */
export interface CaptchaInfo {
  /** 验证码类型（default / go / api 等） */
  captchaType: string;
  /** 验证码输入框字段名（本项目为 code），登录时以该键名提交用户输入 */
  captchaName: string;
  /** 验证码ID的字段名（本项目为 captchaId），登录时以该键名回传 captchaID */
  captchaIdent: string;
  /** 验证码ID，登录时回传给后端 */
  captchaID: string;
  /** 验证码图片地址 */
  captchaURL: string;
  /** 验证码图片 base64 data URL（默认类型验证码存在；优先使用，直接渲染） */
  image?: string;
}

/** SM2 公钥信息 */
export interface SM2KeyInfo {
  /** 下行数据：SM2 公钥（04+X+Y，hex 格式） */
  publicKey: string;
  /** 下行数据：环境标识 key */
  envKey: string;
}

/** 入口状态（首次进入前端时查询，决定先渲染安装向导还是登录页） */
export interface AuthEntryInfo {
  /** 是否已完成初始化（管理员账号密码等初始化数据已写入） */
  installed: boolean;
  /** 未完成初始化时的引导页路径（已完成时为空串） */
  setupPath: string;
  /** 已连接时的数据库类型（如 postgres / mysql / sqlite） */
  dbType?: string;
  /** 已连接时的库名（SQLite 为数据库文件路径） */
  dbDatabase?: string;
  /** 是否启用安全入口。入口启用后随机路径**不会**由本接口下发，
   *  只能由用户在浏览器地址栏输入（#/<入口>/login），前端从 URL / 本地记忆解析 */
  enabled: boolean;
}

/** 登录页背景配置（未启用时仅返回 { on: false }） */
export interface LoginBgInfo {
  /** 下行数据：是否启用自定义背景 */
  on: boolean;
  /** 下行数据：背景图地址（外链原地址，或本站 /api/auth/login-bg/image），可选 */
  url?: string;
  /** 下行数据：背景来源 url=外链 / upload=上传，可选 */
  source?: "url" | "upload";
  /** 下行数据：表单区域遮罩浓度 0-100（越大背景越暗、文字越清晰），可选 */
  mask?: number;
}

/** OAuth 第三方登录提供商（对应 GET /auth/oauth_providers） */
export interface OAuthProvider {
  /** 下行数据：提供商标识 */
  name: string;
  /** 下行数据：展示名 */
  title: string;
  /** 下行数据：授权跳转地址 */
  url: string;
}

/** 安全入口引导页数据（未登录访问端口时展示，不含随机路径） */
export interface SafeEntryGuideStep {
  /** 下行数据：步骤标题 */
  title: string;
  /** 下行数据：步骤说明 */
  description: string;
  /** 下行数据：执行命令列表 */
  commands: string[];
  /** 下行数据：附加提示，可选 */
  note?: string;
}

export interface SafeEntryGuideDeploy {
  /** 下行数据：部署方式 docker / systemd / binary */
  kind: "docker" | "systemd" | "binary";
  /** 下行数据：展示标签 */
  label: string;
  /** 下行数据：二进制文件名 */
  binaryName: string;
  /** 下行数据：二进制路径 */
  binaryPath: string;
  /** 下行数据：工作目录 */
  workDir: string;
  /** 下行数据：配置文件路径 */
  configFile: string;
  /** 下行数据：是否运行在容器内 */
  inContainer: boolean;
}

export interface SafeEntryGuide {
  /** 下行数据：引导标题 */
  title: string;
  /** 下行数据：引导说明 */
  description: string;
  /** 下行数据：部署方式说明 */
  deploy: SafeEntryGuideDeploy;
  /** 下行数据：操作步骤列表 */
  steps: SafeEntryGuideStep[];
  /** 下行数据：额外提示列表 */
  extraTips: string[];
  /** 下行数据：关联请求ID，可选 */
  requestId?: string;
}
