package daemonrpc

// Test hooks for sessionSender byte-cap behavior.
func SetSessionSendByteCapForTest(n int) (restore func()) {
	prev := sessionSendByteCap
	sessionSendByteCap = n
	return func() { sessionSendByteCap = prev }
}
