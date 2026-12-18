import { useEffect, useState } from 'react';
import { fetchLatestRelease, type LatestRelease } from '@/utils/release';

export interface ReleaseState {
  /** 最新 Release；null 表示仍在加载或获取失败 */
  release: LatestRelease | null;
  /** 是否仍在请求 /api/release */
  loading: boolean;
}

/** 挂载后异步获取 CNB 最新版本与下载直链（同源边缘函数代理，不阻塞首屏） */
export function useLatestRelease(): ReleaseState {
  const [release, setRelease] = useState<LatestRelease | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let alive = true;
    fetchLatestRelease().then((result) => {
      if (!alive) return;
      setRelease(result);
      setLoading(false);
    });
    return () => {
      alive = false;
    };
  }, []);

  return { release, loading };
}