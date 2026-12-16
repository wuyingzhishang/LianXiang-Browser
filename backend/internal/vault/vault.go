// Package vault implements the versioned, streaming LXBAK envelope. No paths,
// file names or manifest fields are stored outside the encrypted ZIP stream.
package vault

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const magic = "LXBAK\x01\r\n"
const chunk = 1 << 20
const headerSize = len(magic) + 16 + 2*48
const recoveryPrefix = "LX1-"

var ErrAuth = errors.New("密码或恢复密钥错误，或备份已损坏")

func passwordKey(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 3, 64*1024, 2, 32)
}
func aead(key []byte) cipher.AEAD {
	// Internal keys are always 32 bytes.
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return g
}
func nonce(index uint64) []byte {
	var b [12]byte
	binary.BigEndian.PutUint64(b[4:], index)
	return b[:]
}
func ValidatePassword(password string) error {
	if utf8.RuneCountInString(strings.TrimSpace(password)) < 12 || len(password) > 1024 || strings.HasPrefix(password, recoveryPrefix) {
		return fmt.Errorf("请使用至少 12 个字符的密码，不能以 LX1- 开头")
	}
	return nil
}

// Every file uses fresh random data and recovery keys. Slot 0 and 1 wrap
// only the data key. All frames authenticate both slots and their sequence.
func Seal(dst io.Writer, src io.Reader, password string) (string, error) {
	if err := ValidatePassword(password); err != nil {
		return "", err
	}
	salt, key, recovery := make([]byte, 16), make([]byte, 32), make([]byte, 32)
	defer clear(key)
	defer clear(recovery)
	for _, b := range [][]byte{salt, key, recovery} {
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
	}
	prefix := append([]byte(magic), salt...)
	kek := passwordKey(password, salt)
	defer clear(kek)
	header := aead(kek).Seal(prefix, nonce(0), key, prefix)
	header = aead(recovery).Seal(header, nonce(1), key, prefix)
	if _, err := dst.Write(header); err != nil {
		return "", err
	}
	g := aead(key)
	buf := make([]byte, chunk+g.Overhead())
	var size [4]byte
	for index := uint64(0); ; index++ {
		n, err := io.ReadFull(src, buf[:chunk])
		if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
			return "", err
		}
		binary.BigEndian.PutUint32(size[:], uint32(n))
		if _, err = dst.Write(size[:]); err != nil {
			return "", err
		}
		if _, err = dst.Write(g.Seal(buf[:0], nonce(index), buf[:n], header)); err != nil {
			return "", err
		}
		if n == 0 {
			break
		} // Mandatory authenticated end marker, even at exact chunk boundaries.
	}
	return recoveryPrefix + base64.RawURLEncoding.EncodeToString(recovery), nil
}

// Open writes only to private staging; callers must not publish output until
// authentication, the end marker and the trailing-data check all succeed.
func Open(dst io.Writer, src io.Reader, secret string, maxBytes int64) error {
	header := make([]byte, headerSize)
	if _, err := io.ReadFull(src, header); err != nil || !bytes.Equal(header[:len(magic)], []byte(magic)) {
		return ErrAuth
	}
	prefix := header[:len(magic)+16]
	var kek []byte
	var slot uint64
	if strings.HasPrefix(secret, recoveryPrefix) {
		slot = 1
		var err error
		kek, err = base64.RawURLEncoding.DecodeString(strings.TrimPrefix(secret, recoveryPrefix))
		if err != nil || len(kek) != 32 {
			return ErrAuth
		}
	} else {
		if len(secret) > 1024 {
			return ErrAuth
		}
		kek = passwordKey(secret, prefix[len(magic):])
	}
	defer clear(kek)
	start := uint64(len(prefix)) + slot*48
	key, err := aead(kek).Open(nil, nonce(slot), header[start:start+48], prefix)
	if err != nil {
		return ErrAuth
	}
	defer clear(key)
	g := aead(key)
	buf := make([]byte, chunk+g.Overhead())
	var size [4]byte
	for index := uint64(0); ; index++ {
		if _, err := io.ReadFull(src, size[:]); err != nil {
			return ErrAuth
		}
		n := int64(binary.BigEndian.Uint32(size[:]))
		if n > chunk || n > maxBytes {
			return ErrAuth
		}
		maxBytes -= n
		frame := buf[:n+int64(g.Overhead())]
		if _, err := io.ReadFull(src, frame); err != nil {
			return ErrAuth
		}
		plain, err := g.Open(buf[:0], nonce(index), frame, header)
		if err != nil {
			return ErrAuth
		}
		if n == 0 {
			if _, err := io.ReadFull(src, size[:1]); err != io.EOF {
				return ErrAuth
			}
			return nil
		}
		if _, err = dst.Write(plain); err != nil {
			return err
		}
	}
}
