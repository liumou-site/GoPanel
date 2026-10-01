/**
 * SM2 密码加密工具
 *
 * 与后端 webcore/nging-plugins 的 SM2 加密格式完全兼容：
 * 1. 构造 { p: password, e: envKey, t: timestamp }
 * 2. Base64 编码（UTF-8 安全）
 * 3. SM2 加密（C1C3C2 模式，即 cipherMode=1）
 * 4. 输出 hex 字符串
 *
 * 后端通过 codec.DefaultSM2DecryptHex 解密：hex 解码 → SM2 解密 → Base64 解码
 * 再通过 sessionguard.Unpack 校验 envKey（IP/UA/时间戳）
 */
import { sm2 } from "sm-crypto";

/**
 * 使用 SM2 公钥加密登录密码
 * @param password 明文密码
 * @param publicKeyHex 后端返回的 SM2 公钥（PKIX hex 格式）
 * @param envKey 后端返回的环境密钥（MD5(IP|UA)+时间戳）
 * @returns SM2 加密后的 hex 密文
 */
export function encryptPassword(
  password: string,
  publicKeyHex: string,
  envKey: string,
): string {
  const payload = JSON.stringify({
    p: password,
    e: envKey,
    t: Date.now(),
  });

  // UTF-8 安全的 Base64 编码
  const base64Payload = btoa(unescape(encodeURIComponent(payload)));

  // 从 PKIX 公钥中提取 X+Y 坐标（最后 128 个 hex 字符 = 64 字节）
  let pubKey = publicKeyHex;
  if (pubKey.length > 128) {
    pubKey = pubKey.slice(-128);
  }
  // sm-crypto 期望公钥格式：04 + X(32字节) + Y(32字节) = 130 hex 字符
  pubKey = "04" + pubKey;

  // C1C3C2 模式（cipherMode = 1），与后端 ccs-gm 默认一致
  return sm2.doEncrypt(base64Payload, pubKey, 1);
}
