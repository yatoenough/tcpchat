package protocol

import "bytes"

// ScanServer is a bufio.SplitFunc for server output. It returns complete
// lines without the line ending, like bufio.ScanLines, and also returns the
// key prompt on its own because the server sends it without a newline.
func ScanServer(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}

	// Check the prompt first: whatever the server sends after it (such as
	// "Login failed.\n") may already be in the same buffer.
	prompt := []byte(KeyPrompt)
	if bytes.HasPrefix(data, prompt) {
		return len(prompt), prompt, nil
	}

	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		return i + 1, bytes.TrimSuffix(data[:i], []byte("\r")), nil
	}

	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}
