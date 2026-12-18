/** 复制文本到剪贴板；非安全上下文或旧浏览器回退到 execCommand */
export async function copyText(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch (err) {
    console.error('clipboard API 复制失败，尝试降级方案', err);
  }

  try {
    const area = document.createElement('textarea');
    area.value = text;
    area.setAttribute('readonly', '');
    area.style.position = 'fixed';
    area.style.opacity = '0';
    document.body.appendChild(area);
    area.select();
    const ok = document.execCommand('copy');
    document.body.removeChild(area);
    if (!ok) console.error('execCommand 复制返回 false');
    return ok;
  } catch (err) {
    console.error('复制失败', err);
    return false;
  }
}