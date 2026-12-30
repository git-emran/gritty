package emulator

import (
	"fmt"
	"testing"
)

func BenchmarkParserThroughput(b *testing.B) {
	var payload []byte
	for i := 0; i < 2000; i++ {
		payload = append(payload, []byte(fmt.Sprintf("\x1b[1;32mline %05d\x1b[0m the quick brown fox jumps over the lazy dog 0123456789\r\n", i))...)
	}
	b.SetBytes(int64(len(payload)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		term := NewTerminal(120, 40)
		p := NewParser(term)
		p.Process(payload)
		term.Close()
	}
}
