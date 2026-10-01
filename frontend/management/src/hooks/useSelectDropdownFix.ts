/**
 * antd v6 Select dropdown 位置计算修复
 */
import { useEffect } from "react";

export function useSelectDropdownFix() {
  useEffect(() => {
    let raf = 0;
    let timer: number | null = null;

    const fix = () => {
      raf = 0;
      document
        .querySelectorAll<HTMLElement>(
          ".ant-select-dropdown:not(.ant-select-dropdown-hidden)",
        )
        .forEach((dd) => {
          const rect = dd.getBoundingClientRect();
          if (rect.top > -100 && rect.left > -100) return;
          const openSelect =
            document.querySelector<HTMLElement>(".ant-select-open");
          if (!openSelect) return;
          const tRect = openSelect.getBoundingClientRect();
          dd.style.inset = "auto";
          dd.style.top = `${tRect.bottom + 4}px`;
          dd.style.left = `${tRect.left}px`;
          dd.style.transform = "none";
        });
    };

    timer = window.setInterval(() => {
      if (raf) return;
      raf = requestAnimationFrame(fix);
    }, 200);

    return () => {
      if (timer) clearInterval(timer);
      if (raf) cancelAnimationFrame(raf);
    };
  }, []);
}
