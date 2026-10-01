export interface DNSAccountFormData {
  /** 上行参数：账号备注名 */
  name: string;
  /** 上行参数：DNS 服务商标识 */
  provider: string;
  /** 上行参数：AccessKey，可选 */
  access_key?: string;
  /** 上行参数：AccessSecret，可选 */
  access_secret?: string;
  /** 上行参数：API Token，可选 */
  api_token?: string;
  /** 上行参数：地域，可选 */
  region?: string;
  /** 上行参数：备注，可选 */
  remark?: string;
  /** 上行参数：是否启用，可选 */
  enabled?: string;
  /** 上行参数：证书签发用 CA 标识，可选 */
  cert_provider?: string;
  /** 上行参数：证书签发 CA 自定义地址，可选 */
  cert_endpoint?: string;
}
