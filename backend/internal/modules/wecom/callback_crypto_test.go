package wecom

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"testing"
)

const (
	testToken  = "QDG6eK"
	testAESKey = "jWmYm7qr5nMoAUwZRjGtBxmz3KA1tkAj3ykkR6q2B2C"
	testCorpID = "wx5823bf96d3bd56c7"
)

func newTestCrypto(t *testing.T) *CallbackCrypto {
	t.Helper()
	c, err := NewCallbackCrypto(testToken, testAESKey, testCorpID)
	if err != nil {
		t.Fatalf("NewCallbackCrypto: %v", err)
	}
	return c
}

func pkcs7Pad(data []byte, blockSize int) []byte {
	pad := blockSize - len(data)%blockSize
	return append(data, bytes.Repeat([]byte{byte(pad)}, pad)...)
}

// encryptForTest mirrors WeCom's encryption scheme.
func encryptForTest(t *testing.T, c *CallbackCrypto, msg []byte, receiveID string) string {
	t.Helper()
	var buf bytes.Buffer
	buf.Write([]byte("0123456789abcdef")) // 16 "random" bytes
	lenBytes := make([]byte, 4)
	binary.BigEndian.PutUint32(lenBytes, uint32(len(msg)))
	buf.Write(lenBytes)
	buf.Write(msg)
	buf.WriteString(receiveID)

	plain := pkcs7Pad(buf.Bytes(), wecomPadBlockSize)
	block, err := aes.NewCipher(c.key)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]byte, len(plain))
	cipher.NewCBCEncrypter(block, c.key[:aes.BlockSize]).CryptBlocks(out, plain)
	return base64.StdEncoding.EncodeToString(out)
}

func TestNewCallbackCrypto_Validation(t *testing.T) {
	if _, err := NewCallbackCrypto("", testAESKey, testCorpID); err == nil {
		t.Error("expected error for empty token")
	}
	if _, err := NewCallbackCrypto(testToken, "short", testCorpID); err == nil {
		t.Error("expected error for short key")
	}
	if _, err := NewCallbackCrypto(testToken, testAESKey, ""); err == nil {
		t.Error("expected error for empty corp id")
	}
	bad := "!!!!" + testAESKey[4:]
	if _, err := NewCallbackCrypto(testToken, bad, testCorpID); err == nil {
		t.Error("expected error for non-base64 key")
	}
}

func TestCallbackCrypto_RoundTrip(t *testing.T) {
	c := newTestCrypto(t)
	for _, n := range []int{0, 1, 11, 12, 13, 31, 32, 33, 100, 4096} {
		msg := bytes.Repeat([]byte("x"), n)
		enc := encryptForTest(t, c, msg, testCorpID)
		sig := c.Signature("1409659589", "263014780", enc)
		got, err := c.VerifyAndDecrypt(sig, "1409659589", "263014780", enc)
		if err != nil {
			t.Fatalf("len %d: %v", n, err)
		}
		if !bytes.Equal(got, msg) {
			t.Fatalf("len %d: round trip mismatch", n)
		}
	}
}

func TestCallbackCrypto_SignatureMismatch(t *testing.T) {
	c := newTestCrypto(t)
	enc := encryptForTest(t, c, []byte("hello"), testCorpID)
	sig := c.Signature("1", "2", enc)

	cases := map[string][4]string{
		"wrong signature": {"0000000000000000000000000000000000000000", "1", "2", enc},
		"tampered ts":     {sig, "9", "2", enc},
		"tampered nonce":  {sig, "1", "9", enc},
		"empty":           {"", "1", "2", enc},
	}
	for name, tc := range cases {
		if _, err := c.VerifyAndDecrypt(tc[0], tc[1], tc[2], tc[3]); !errors.Is(err, ErrCallbackInvalidSignature) {
			t.Errorf("%s: want ErrCallbackInvalidSignature, got %v", name, err)
		}
	}

	other, _ := NewCallbackCrypto("other-token", testAESKey, testCorpID)
	if _, err := other.VerifyAndDecrypt(sig, "1", "2", enc); !errors.Is(err, ErrCallbackInvalidSignature) {
		t.Errorf("wrong token: want ErrCallbackInvalidSignature, got %v", err)
	}
}

func TestCallbackCrypto_ReceiverMismatch(t *testing.T) {
	c := newTestCrypto(t)
	enc := encryptForTest(t, c, []byte("hello"), "ww-other-corp")
	sig := c.Signature("1", "2", enc)
	if _, err := c.VerifyAndDecrypt(sig, "1", "2", enc); !errors.Is(err, ErrCallbackReceiverMismatch) {
		t.Fatalf("want ErrCallbackReceiverMismatch, got %v", err)
	}
}

func TestCallbackCrypto_BadCiphertext(t *testing.T) {
	c := newTestCrypto(t)
	for name, enc := range map[string]string{
		"not base64":      "%%%",
		"empty":           "",
		"not block-sized": base64.StdEncoding.EncodeToString([]byte("abc")),
		"garbage block":   base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x41}, 32)),
	} {
		if _, err := c.Decrypt(enc); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}

	// Wrong key decrypts to garbage: padding/length/receiveid check must fail.
	other, _ := NewCallbackCrypto(testToken, "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG", testCorpID)
	enc := encryptForTest(t, other, []byte("hello"), testCorpID)
	if _, err := c.Decrypt(enc); err == nil {
		t.Error("wrong key: expected error")
	}
}

func TestPKCS7Unpad32(t *testing.T) {
	block := func(n int, pad byte) []byte {
		b := bytes.Repeat([]byte{'a'}, n)
		return append(b, bytes.Repeat([]byte{pad}, 32-n)...)
	}
	full := bytes.Repeat([]byte{32}, 32) // data length multiple of 32 -> full pad block

	tests := []struct {
		name    string
		in      []byte
		wantLen int
		wantErr bool
	}{
		{"pad 1", block(31, 1), 31, false},
		{"pad 31", block(1, 31), 1, false},
		{"full block pad 32", full, 0, false},
		{"pad 0", block(31, 0), 0, true},
		{"pad 33", append(bytes.Repeat([]byte{'a'}, 31), 33), 0, true},
		{"inconsistent pad bytes", append(bytes.Repeat([]byte{'a'}, 29), 9, 3, 3), 0, true},
		{"pad longer than data", []byte{5, 5}, 0, true},
		{"empty", nil, 0, true},
	}
	for _, tt := range tests {
		got, err := pkcs7Unpad(tt.in, 32)
		if tt.wantErr {
			if err == nil {
				t.Errorf("%s: expected error", tt.name)
			}
			continue
		}
		if err != nil || len(got) != tt.wantLen {
			t.Errorf("%s: got len %d err %v, want len %d", tt.name, len(got), err, tt.wantLen)
		}
	}

	// Padding helper used by tests must produce a full 32-byte pad block for
	// aligned input, matching WeCom's variant.
	if p := pkcs7Pad(make([]byte, 32), 32); len(p) != 64 || p[63] != 32 {
		t.Errorf("pkcs7Pad aligned input: len %d last %d", len(p), p[len(p)-1])
	}
}

func TestApprovalTransitionNeeded(t *testing.T) {
	tests := []struct {
		cur, next ApprovalStatus
		want      bool
	}{
		{ApprovalStatusPending, ApprovalStatusPending, false},
		{ApprovalStatusApproved, ApprovalStatusApproved, false},
		{ApprovalStatusPending, ApprovalStatusApproved, true},
		{ApprovalStatusPending, ApprovalStatusRejected, true},
		{ApprovalStatusApproved, ApprovalStatusPending, false},
		{ApprovalStatusCancelled, ApprovalStatusPending, false},
		{ApprovalStatusApproved, ApprovalStatusCancelled, true},
	}
	for _, tt := range tests {
		if got := approvalTransitionNeeded(tt.cur, tt.next); got != tt.want {
			t.Errorf("%s -> %s: got %v want %v", tt.cur, tt.next, got, tt.want)
		}
	}
}

// Official sample from WeCom's callback docs / sample code (URL verification).
func TestCallbackCrypto_OfficialVector(t *testing.T) {
	c := newTestCrypto(t)
	const (
		msgSignature = "5c45ff5e21c57e6ad56bac8758b79b1d9ac89fd3"
		timestamp    = "1409659589"
		nonce        = "263014780"
		echostr      = "P9nAzCzyDtyTWESHep1vC5X9xho/qYX3Zpb4yKa9SKld1DsH3Iyt3tP3zNdtp+4RPcs8TgAE7OaBO+FZXvnaqQ=="
	)
	msg, err := c.VerifyAndDecrypt(msgSignature, timestamp, nonce, echostr)
	if err != nil {
		t.Fatalf("VerifyAndDecrypt: %v", err)
	}
	if string(msg) != "1616140317555161061" {
		t.Fatalf("unexpected echostr plaintext %q", msg)
	}
}
