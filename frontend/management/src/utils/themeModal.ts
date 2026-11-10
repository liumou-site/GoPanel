/**
 * 主题感知的 Modal 静态调用桥。
 *
 * antd 的静态 `Modal.confirm` 不在 React 树内，拿不到 ConfigProvider 的
 * 主题（暗色下弹窗仍是亮样式）与设计令牌。`<ModalBridge />` 挂在应用根的
 * `<AntdApp>` 内捕获 `App.useApp()` 的 modal 实例；模块级函数经 `appModal()`
 * 取用，弹窗即可跟随暗/浅主题。挂载完成前的兜底回退原生静态 Modal（保证
 * 永远可用），实际交互发生时桥早已就绪。
 */
import { useEffect } from "react";
import { App, Modal } from "antd";
import type { ModalFuncProps } from "antd";
import type { HookAPI as ModalHookAPI } from "antd/es/modal/useModal";

/** 调用方实际用到的最小 modal 面（静态与 Hook 实例都满足该结构） */
interface ThemeModalLike {
  confirm: (config: ModalFuncProps) => {
    destroy: () => void;
    update: (config: ModalFuncProps) => void;
  };
}

let modalRef: ModalHookAPI | null = null;

/** 应用根挂载一次：捕获跟随主题的 modal 实例 */
export function ModalBridge() {
  const { modal } = App.useApp();
  useEffect(() => {
    modalRef = modal;
    return () => {
      modalRef = null;
    };
  }, [modal]);
  return null;
}

/** 返回主题感知的 modal 实例（未就绪时回退原生静态 Modal） */
export function appModal(): ThemeModalLike {
  return modalRef ?? Modal;
}
