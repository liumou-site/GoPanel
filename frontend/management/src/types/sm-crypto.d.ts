declare module "sm-crypto" {
  export interface Sm2KeyPair {
    /** SM2 私钥（hex 格式） */
    privateKey: string;
    /** SM2 公钥（04+X+Y，hex 格式） */
    publicKey: string;
  }

  export const sm2: {
    /**
     * SM2 加密
     * @param msg 明文
     * @param publicKey 公钥（04 + X + Y，hex格式）
     * @param cipherMode 1=C1C3C2, 0=C1C2C3
     * @returns hex 密文
     */
    doEncrypt(msg: string, publicKey: string, cipherMode?: number): string;
    /**
     * SM2 解密
     * @param cipher hex 密文
     * @param privateKey 私钥（hex格式）
     * @param cipherMode 1=C1C3C2, 0=C1C2C3
     * @returns 明文
     */
    doDecrypt(cipher: string, privateKey: string, cipherMode?: number): string;
    /** 生成密钥对 */
    generateKeyPair(): Sm2KeyPair;
  };

  export const sm3: {
    (msg: string): string;
  };

  export const sm4: {
    encrypt(
      msg: string,
      key: string,
      options?: Record<string, unknown>,
    ): string;
    decrypt(
      cipher: string,
      key: string,
      options?: Record<string, unknown>,
    ): string;
  };
}
