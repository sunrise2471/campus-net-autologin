package mobile

import "cnal/internal/app"

// ImportBundle 安卓导入配置包：配置写 configPath，凭据经注入的 CredentialSink
// 落 Keystore（memoryCredentials.Save → sink）。gomobile 只暴露 JSON 字符串与
// error；摘要由 app 层生成，避免安卓侧再拼一份文案。
func ImportBundle(configPath, jsonText string) (string, error) {
	s, err := app.ImportBundle(configPath, []byte(jsonText))
	if err != nil {
		return s.String(), err
	}
	// 手机端清物理层参数：配置包从 PC 迁移带入来源设备的网卡/DNS，
	// 在手机 WiFi 下会让绑源探测失败误报门户不可达。账号/凭据不受影响。
	if err := app.StripPhysicalConfig(configPath); err != nil {
		return s.String(), err
	}
	return s.String(), nil
}
