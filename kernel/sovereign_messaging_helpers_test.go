package kernel

// Read 只给测试用：ReadAt(msg, 0) 的薄壳（不带“现在”时刻，不触发过期）。
// 产品路径（暖心页 /api/dm/read）一律走带时刻的 ReadAt，所以这个壳从正式代码里挪到了这里。
func (d *DirectChannel) Read(msg *EncryptedMessage) ([]byte, error) {
	return d.ReadAt(msg, 0)
}
