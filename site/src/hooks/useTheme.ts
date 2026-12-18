import { useCallback, useEffect, useState } from 'react';

type Theme = 'dark' | 'light';

function currentTheme(): Theme {
  const attr = document.documentElement.getAttribute('data-theme');
  return attr === 'light' ? 'light' : 'dark';
}

/** 主题切换：与 index.html 的首屏脚本共用 localStorage 键 */
export function useTheme(): [Theme, () => void] {
  const [theme, setTheme] = useState<Theme>(currentTheme);

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme);
  }, [theme]);

  const toggle = useCallback(() => {
    setTheme((prev) => {
      const next: Theme = prev === 'dark' ? 'light' : 'dark';
      try {
        localStorage.setItem('gopanel-site-theme', next);
      } catch (err) {
        console.error('保存主题偏好失败', err);
      }
      return next;
    });
  }, []);

  return [theme, toggle];
}