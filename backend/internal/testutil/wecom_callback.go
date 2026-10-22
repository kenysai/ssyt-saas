package testutil

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/binary"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/modules/wecom"
)

var callbackSeq atomic.Int64

// The WeCom callback ("接收消息与事件") is configured in the test environment, so its routes exist like in production.
const (
	weComCallbackToken  = "test-callback-token"
	weComCallbackAESKey = "jWmYm7qr5nMoAUwZRjGtBxmz3KA1tkAj3ykkR6q2B2C" // 43 characters, as the WeCom console gives it
	weComCorpID         = "test-corp"
)

// WeComCallback returns the path (with signature, timestamp and nonce) and the body of a callback delivery of
// inner (the decrypted event XML), encrypted and signed the way WeCom does it. forged spoils the signature.
// The delivery is stamped with the current time and a nonce of its own, so that two deliveries are never taken for a replay.
func (e *Env) WeComCallback(t testing.TB, inner string, forged bool) (path string, body []byte) {
	t.Helper()
	return e.WeComCallbackAt(t, inner, forged, time.Now())
}

// WeComCallbackAt is WeComCallback for a delivery stamped with the given time (a stale or future one is refused).
func (e *Env) WeComCallbackAt(t testing.TB, inner string, forged bool, at time.Time) (path string, body []byte) {
	t.Helper()
	crypto, err := wecom.NewCallbackCrypto(weComCallbackToken, weComCallbackAESKey, weComCorpID)
	if err != nil {
		t.Fatal(err)
	}
	key, err := base64.StdEncoding.DecodeString(weComCallbackAESKey + "=")
	if err != nil {
		t.Fatal(err)
	}
	// 16 random bytes, the length of the message (4 bytes, big endian), the message, the corp id; PKCS#7 to 32 bytes.
	var plain bytes.Buffer
	plain.WriteString("0123456789abcdef")
	n := make([]byte, 4)
	binary.BigEndian.PutUint32(n, uint32(len(inner)))
	plain.Write(n)
	plain.WriteString(inner)
	plain.WriteString(weComCorpID)
	pad := 32 - plain.Len()%32
	plain.Write(bytes.Repeat([]byte{byte(pad)}, pad))
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]byte, plain.Len())
	cipher.NewCBCEncrypter(block, key[:aes.BlockSize]).CryptBlocks(out, plain.Bytes())
	enc := base64.StdEncoding.EncodeToString(out)

	timestamp, nonce := strconv.FormatInt(at.Unix(), 10), "test-nonce-"+strconv.FormatInt(callbackSeq.Add(1), 10)
	sig := crypto.Signature(timestamp, nonce, enc)
	if forged {
		sig = "0000000000000000000000000000000000000000"
	}
	path = "/api/wecom/callback?msg_signature=" + sig + "&timestamp=" + timestamp + "&nonce=" + nonce
	body = []byte("<xml><ToUserName><![CDATA[" + weComCorpID + "]]></ToUserName><Encrypt><![CDATA[" + enc + "]]></Encrypt></xml>")
	return path, body
}
