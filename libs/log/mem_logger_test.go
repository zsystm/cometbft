package log

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

func decompressAll(t *testing.T, in []byte) string {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(in))
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	defer zr.Close()
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("read gz: %v", err)
	}
	return string(out)
}

func TestMemLoggerBasic(t *testing.T) {
	l := NewMemLogger(MemLoggerConfig{
		Interval:             50 * time.Millisecond,
		MaxUncompressedBytes: 1 << 12, // 4KB
		GzipLevel:            5,
	})
	defer l.Close()

	l.Info("hello", "a", 1)
	l.Debug("world", "b", "x")
	l.Error("oops", "c", true)

	// allow tick-based compression at least once
	time.Sleep(80 * time.Millisecond)

	var buf bytes.Buffer
	if err := l.FlushToWriter(&buf); err != nil {
		t.Fatalf("flush: %v", err)
	}

	s := decompressAll(t, buf.Bytes())
	if !strings.Contains(s, `"_msg":"hello"`) || !strings.Contains(s, `"level":"info"`) {
		t.Fatalf("missing info event: %s", s)
	}
	if !strings.Contains(s, `"level":"debug"`) {
		t.Fatalf("missing debug event: %s", s)
	}
	if !strings.Contains(s, `"level":"error"`) {
		t.Fatalf("missing error event: %s", s)
	}
}

func TestMemLoggerWithContext(t *testing.T) {
	l := NewMemLogger(MemLoggerConfig{Interval: 20 * time.Millisecond})
	defer l.Close()

	l2 := l.With("module", "consensus")
	l2.Info("vote", "height", 12)

	time.Sleep(30 * time.Millisecond)

	var buf bytes.Buffer
	if err := l.FlushToWriter(&buf); err != nil {
		t.Fatalf("flush: %v", err)
	}
	s := decompressAll(t, buf.Bytes())
	if !strings.Contains(s, `"module":"consensus"`) {
		t.Fatalf("missing module field: %s", s)
	}
}

func TestDumpUncompressed(t *testing.T) {
	l := NewMemLogger(MemLoggerConfig{Interval: 100 * time.Millisecond})
	defer l.Close()

	l.Info("inline")
	var out bytes.Buffer
	if err := l.DumpUncompressed(&out); err != nil {
		t.Fatalf("dump: %v", err)
	}
	if got := out.String(); !strings.Contains(got, `"_msg":"inline"`) {
		t.Fatalf("unexpected content: %q", got)
	}
}

type demoStringer struct{ a int }

func (d demoStringer) String() string { return fmt.Sprintf("demo:%d", d.a) }

func TestMemLoggerStringerValues(t *testing.T) {
	l := NewMemLogger(MemLoggerConfig{Interval: 10 * time.Millisecond})
	defer l.Close()

	l.Info("stringer", "conn", demoStringer{a: 7})
	time.Sleep(15 * time.Millisecond)

	var buf bytes.Buffer
	if err := l.FlushToWriter(&buf); err != nil {
		t.Fatalf("flush: %v", err)
	}
	s := decompressAll(t, buf.Bytes())
	if !strings.Contains(s, `"conn":"demo:7"`) {
		t.Fatalf("expected stringified value, got: %s", s)
	}
}
