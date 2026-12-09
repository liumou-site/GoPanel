/** 安装向导步骤索引（useInstallDrawer 与 InstallDrawer 共用） */

/** 第一步：配置参数 */
export const STEP_PARAMS = 0;
/** 第二步：选择网络（Docker 应用；binary / package 跳过） */
export const STEP_NETWORK = 1;
/** 第三步：确认编排 */
export const STEP_COMPOSE = 2;

/** 第四步：安装进度（后台任务实时日志） */
export const STEP_PROGRESS = 3;
