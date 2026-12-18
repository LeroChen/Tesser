package win32

var sequence = user32.NewProc("GetClipboardSequenceNumber")

func ClipboardSequence() uint32 {
	value, _, _ := sequence.Call()
	return uint32(value)
}
