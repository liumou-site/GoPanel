/**
 * 安装版本列表的取数镜像源：跟随「镜像源」参数解析当前实际镜像。
 *
 * 应用快照不区分镜像源，所以版本列表必须把当前表单渲染出的镜像地址带给
 * 服务端；镜像源变化时重新取数，手动刷新也以新地址为准。
 */
import { useCallback, useEffect, useRef } from "react";
import type { FormInstance } from "antd";
import { previewStoreChannelImage } from "@/api/store";
import { normalizeSubmitValues } from "./DynamicOptionForm";

/** 去掉 tag / digest，只保留「镜像源 + 仓库路径」用于判断是否换了源 */
export function storeRepoKey(image: string): string {
  let ref = (image || "").trim().split("@")[0];
  const slash = ref.lastIndexOf("/");
  const colon = ref.indexOf(":", slash + 1);
  if (colon > slash) ref = ref.slice(0, colon);
  return ref;
}

interface ImageSourceOptions {
  appId: number;
  channel: string;
  form: FormInstance;
  /** 当前版本 tag（只用于渲染地址，不参与是否换源的判断） */
  versionRef: { current: string };
  /** 表单值序列化，变化时重新解析镜像 */
  watchKey: string;
  /** 仅容器应用且非滚动标签渠道需要版本列表 */
  enabled: boolean;
  /** 镜像源变化后的回调（重新拉取 tag） */
  onSourceChange: () => void;
}

/** 解析当前表单对应的实际镜像，并在镜像仓库变化时触发重新取数 */
export function useStoreImageSource({
  appId,
  channel,
  form,
  versionRef,
  watchKey,
  enabled,
  onSourceChange,
}: ImageSourceOptions) {
  const imageRef = useRef("");
  const repoRef = useRef("");
  const loadedRef = useRef(false);
  const callbackRef = useRef(onSourceChange);
  callbackRef.current = onSourceChange;

  const resolve = useCallback(async () => {
    const raw = (form.getFieldsValue(true) || {}) as Record<string, unknown>;
    try {
      const res = await previewStoreChannelImage(
        appId,
        channel,
        normalizeSubmitValues(raw),
        versionRef.current || "",
      );
      const image = (res.image || "").trim();
      // 参数未填全时地址里还有 ${...}，此时不当作可用的镜像源
      return image.includes("${") ? "" : image;
    } catch {
      return "";
    }
  }, [appId, channel, form, versionRef]);

  useEffect(() => {
    if (!enabled) return;
    let cancelled = false;
    const timer = setTimeout(async () => {
      const image = await resolve();
      if (cancelled) return;
      const repo = storeRepoKey(image);
      if (loadedRef.current && repo === repoRef.current) return;
      imageRef.current = image;
      repoRef.current = repo;
      loadedRef.current = true;
      callbackRef.current();
    }, 350);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [enabled, resolve, watchKey]);

  /** 手动刷新前重新解析，避免刚改镜像源就点刷新时仍用旧地址 */
  const refresh = useCallback(async () => {
    const image = await resolve();
    imageRef.current = image;
    repoRef.current = storeRepoKey(image);
    loadedRef.current = true;
  }, [resolve]);

  return { imageRef, refresh };
}
