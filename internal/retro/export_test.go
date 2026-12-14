package retro

var MachineText = machineText

// RoleOf は課題の番号とプロファイルから roleOf を呼ぶ。
func RoleOf(id, profile string) string { return roleOf(&task{id: id, profile: profile}) }

var WrappedText = wrappedText
