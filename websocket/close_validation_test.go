package websocket

import (
	"encoding/binary"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestRoadmapAuditRejectsMalformedCloseFrame(t *testing.T) {
	conn, server := dialUpgraded(t, Config{}, OpcodeClose, []byte{0x03})
	defer conn.Close()
	defer server.Close()
	if err := conn.SetDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	op, payload, _, err := readFrame(t, conn)
	if err != nil {
		t.Fatal(err)
	}
	if op != OpcodeClose || len(payload) < 2 || binary.BigEndian.Uint16(payload[:2]) != 1002 {
		t.Fatalf("one-byte close payload must be rejected with 1002; got opcode=%d payload=%x", op, payload)
	}
}

func TestCloseFrameStatusAndReasonValidation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		payload []byte
		want    uint16
	}{
		{"empty", nil, 1000},
		{"normal", []byte{3, 232}, 1000},
		{"registered service restart", []byte{3, 244}, 1000},
		{"application code", []byte{15, 160}, 1000},
		{"reserved code", []byte{3, 237}, 1002},
		{"out of range", []byte{19, 136}, 1002},
		{"invalid UTF-8", []byte{3, 232, 255}, 1007},
		{"valid reason", []byte{3, 232, 'o', 'k'}, 1000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn, server := dialUpgraded(t, Config{}, OpcodeClose, tc.payload)
			defer conn.Close()
			defer server.Close()
			op, payload, _, err := readFrame(t, conn)
			if err != nil {
				t.Fatal(err)
			}
			if op != OpcodeClose || len(payload) < 2 || binary.BigEndian.Uint16(payload[:2]) != tc.want {
				t.Fatalf("close response = %x, want %d", payload, tc.want)
			}
		})
	}
}

func TestSendCloseReason(t *testing.T) {
	prefix := strings.Repeat("x", 120)
	for _, tc := range []struct {
		name, reason, want string
	}{
		{"empty", "", ""},
		{"ASCII overflow", prefix + "abcd", prefix + "abc"},
		{"exact fit", prefix + "中", prefix + "中"},
		{"split two bytes", prefix + "abé", prefix + "ab"},
		{"split three bytes", prefix + "a中", prefix + "a"},
		{"split four bytes", prefix + "🙂", prefix},
		{"literal replacement", "a\uFFFDb\xfftail", "a\uFFFDb"},
		{"complete before invalid byte", prefix + "abc\x80", prefix + "abc"},
		{"invalid encoding", "ok\xfftail", "ok"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, server := netPipeConn(t)
			defer client.Close()
			defer server.Close()
			go server.SendClose(closeNormal, tc.reason)
			op, payload, fin, err := readFrame(t, client)
			if err != nil {
				t.Fatal(err)
			}
			if op != OpcodeClose || !fin || len(payload) < 2 || binary.BigEndian.Uint16(payload) != closeNormal || string(payload[2:]) != tc.want {
				t.Fatalf("close frame opcode=%d fin=%v body=%q, want reason %q", op, fin, payload, tc.want)
			}
		})
	}
}

func FuzzCloseReasonPrefix(f *testing.F) {
	for _, s := range []string{"abc", "a\xff", "\xc0\x81", "é\xc2X", "🙂\uFFFD", strings.Repeat("λ", 64)} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, reason string) {
		end := 0
		for end < len(reason) && end < 123 {
			r, n := utf8.DecodeRuneInString(reason[end:])
			if (r == utf8.RuneError && n == 1) || end+n > 123 {
				break
			}
			end += n
		}
		if got := sanitizeReason(reason); got != reason[:end] {
			t.Fatalf("got %q, want %q", got, reason[:end])
		}
	})
}
