export interface SetupAdminParams {
  /** 上行参数：初始化管理员用户名 */
  admin_user: string;
  /** 上行参数：初始化管理员密码（SM2 加密 hex 密文） */
  admin_pass: string;
}
