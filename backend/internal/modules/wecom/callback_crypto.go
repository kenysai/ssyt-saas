package wecom

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
)

// WeCom "接收消息与事件" callback crypto (企业内部应用). No DB dependency so it
// can be unit tested in isolation.
//
//   - msg_signature = hex(sha1(sort([token, timestamp, nonce, encrypted]).join("")))
//   - AES key = base64decode(EncodingAESKey + "="), 32 bytes; AES-256-CBC with
//     IV = key[:16]; PKCS#7 padding with a 32-byte block.
//   - plaintext = random(16) + msg_len(4, big-endian) + msg + receiveid(corpid)

const wecomPadBlockSize = 32

var (
	ErrCallbackInvalidSignature = errors.New("wecom callback: invalid signature")
	ErrCallbackDecrypt          = errors.New("wecom callback: decrypt failed")
	ErrCallbackReceiverMismatch = errors.New("wecom callback: receiveid mismatch")
	ErrCallbackStale            = errors.New("wecom callback: timestamp outside the accepted window")
	ErrCallbackReplayed         = errors.New("wecom callback: delivery already seen")
)

// CallbackCrypto verifies and decrypts WeCom callback payloads.
type CallbackCrypto struct {
	token     string
	key       []byte
	receiveID string
}

// NewCallbackCrypto builds a CallbackCrypto from the console-configured Token,
// 43-char EncodingAESKey and the CorpID (receiveid for 企业内部应用).
func NewCallbackCrypto(token, encodingAESKey, receiveID string) (*CallbackCrypto, error) {
	if token == "" || receiveID == "" {
		return nil, errors.New("wecom callback: token and corp id are required")
	}
	if len(encodingAESKey) != 43 {
		return nil, errors.New("wecom callback: EncodingAESKey must be 43 characters")
	}
	key, err := base64.StdEncoding.DecodeString(encodingAESKey + "=")
	if err != nil || len(key) != 32 {
		return nil, errors.New("wecom callback: invalid EncodingAESKey")
	}
	return &CallbackCrypto{token: token, key: key, receiveID: receiveID}, nil
}

// Signature computes msg_signature for the given parameters.
func (c *CallbackCrypto) Signature(timestamp, nonce, encrypted string) string {
	parts := []string{c.token, timestamp, nonce, encrypted}
	sort.Strings(parts)
	sum := sha1.Sum([]byte(strings.Join(parts, "")))
	return hex.EncodeToString(sum[:])
}

// VerifyAndDecrypt checks msg_signature and returns the decrypted msg.
func (c *CallbackCrypto) VerifyAndDecrypt(msgSignature, timestamp, nonce, encrypted string) ([]byte, error) {
	expected := c.Signature(timestamp, nonce, encrypted)
	if subtle.ConstantTimeCompare([]byte(expected), []byte(strings.ToLower(msgSignature))) != 1 {
		return nil, ErrCallbackInvalidSignature
	}
	return c.Decrypt(encrypted)
}

// Decrypt decrypts a base64 ciphertext and validates the receiveid.
func (c *CallbackCrypto) Decrypt(encrypted string) ([]byte, error) {
	ciphertext, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil {
		return nil, ErrCallbackDecrypt
	}
	if len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
		return nil, ErrCallbackDecrypt
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return nil, ErrCallbackDecrypt
	}
	plain := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, c.key[:aes.BlockSize]).CryptBlocks(plain, ciphertext)

	plain, err = pkcs7Unpad(plain, wecomPadBlockSize)
	if err != nil {
		return nil, ErrCallbackDecrypt
	}
	if len(plain) < 20 {
		return nil, ErrCallbackDecrypt
	}
	msgLen := int(binary.BigEndian.Uint32(plain[16:20]))
	if 20+msgLen > len(plain) {
		return nil, ErrCallbackDecrypt
	}
	msg := plain[20 : 20+msgLen]
	receiveID := plain[20+msgLen:]
	if subtle.ConstantTimeCompare(receiveID, []byte(c.receiveID)) != 1 {
		return nil, ErrCallbackReceiverMismatch
	}
	return msg, nil
}

func pkcs7Unpad(data []byte, blockSize int) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("empty data")
	}
	pad := int(data[len(data)-1])
	if pad < 1 || pad > blockSize || pad > len(data) {
		return nil, errors.New("invalid padding")
	}
	for _, b := range data[len(data)-pad:] {
		if int(b) != pad {
			return nil, errors.New("invalid padding")
		}
	}
	return data[:len(data)-pad], nil
}
