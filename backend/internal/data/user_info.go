package data

// UserInfo 是 src/data/userInfo.ts 的共享考生信息。
var UserInfo = struct {
	Name        string `json:"name"`
	Avatar      string `json:"avatar"`
	DisplayName string `json:"displayName"`
}{
	Name:        "陈明",
	Avatar:      "https://api.dicebear.com/7.x/avataaars/svg?seed=ChenMing",
	DisplayName: "陈明 (我)",
}
