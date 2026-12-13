package mobile

import "cnal/internal/app"

// ImportBundle 安卓导入配置包：配置写 configPath，凭据经注入的 CredentialSink
// 落 Keystore（memoryCredentials.Save → sink）。gomobile 只暴露 JSON 字符串与
// error；摘要由 app 层生成，避免安卓侧再拼一份文案。
func ImportBundle(configPath, jsonText string) (string, error) {
	s, err := app.ImportBundle(configPath, []byte(jsonText))
	return s.String(), err
}
