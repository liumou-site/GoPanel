package desktop

// ConfigView 当前 [desktop] 连接参数（口令只回传是否已设置，不回传明文）。
type ConfigView struct {
	Enabled         bool   `json:"enabled"`
	Display         string `json:"display"`
	VNCAddr         string `json:"vnc_addr"`
	VNCAddrForGuacd string `json:"vnc_addr_for_guacd"`
	GuacdAddr       string `json:"guacd_addr"`
	AutoStartVNC    bool   `json:"auto_start_vnc"`
	VNCPasswordSet  bool   `json:"vnc_password_set"`
}

// ConfigUpdate 连接参数保存请求。
type ConfigUpdate struct {
	Enabled         bool   `json:"enabled"`
	Display         string `json:"display"`
	VNCAddr         string `json:"vnc_addr"`
	VNCAddrForGuacd string `json:"vnc_addr_for_guacd"`
	GuacdAddr       string `json:"guacd_addr"`
	AutoStartVNC    bool   `json:"auto_start_vnc"`
	// VNCPassword nil=不修改；空串=清除；非空=设置为该值。
	VNCPassword *string `json:"vnc_password"`
}
