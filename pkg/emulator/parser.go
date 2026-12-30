package emulator

// Parser feeds pty bytes into the libghostty terminal.
// The previous hand-written ANSI parser has been replaced; this type remains
// so existing wiring in cmd/term stays stable.
type Parser struct {
	terminal *Terminal
}

// NewParser creates a parser associated with a terminal.
func NewParser(t *Terminal) *Parser {
	return &Parser{terminal: t}
}

// Process parses a stream of bytes and updates the terminal state.
func (p *Parser) Process(data []byte) {
	if p == nil || p.terminal == nil {
		return
	}
	p.terminal.Write(data)
}
