package confType

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
)

// ========== CBC 模式部分 ==========

// PKCS7 填充
func pkcs7Pad(data []byte, blockSize int) []byte {
	padLen := blockSize - len(data)%blockSize
	pad := bytesRepeat(byte(padLen), padLen)
	return append(data, pad...)
}

func pkcs7Unpad(data []byte, blockSize int) ([]byte, error) {
	if len(data) == 0 || len(data)%blockSize != 0 {
		return nil, errors.New("invalid padded data")
	}
	padLen := int(data[len(data)-1])
	if padLen == 0 || padLen > blockSize {
		return nil, errors.New("invalid padding")
	}
	for i := 0; i < padLen; i++ {
		if data[len(data)-1-i] != byte(padLen) {
			return nil, errors.New("invalid padding content")
		}
	}
	return data[:len(data)-padLen], nil
}

func bytesRepeat(b byte, count int) []byte {
	out := make([]byte, count)
	for i := range out {
		out[i] = b
	}
	return out
}

// NormalizeAESKey 获取Key的sha256的值 将AES密钥长度生成为固定的长度处理
func NormalizeAESKey(key []byte) []byte {
	hash := sha256.Sum256(key)
	return hash[:]
}

// AES CBC 加密
func AesEncryptCBC(plain, keyVal []byte) ([]byte, error) {
	key := NormalizeAESKey(keyVal)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	blockSize := block.BlockSize() // 16
	plainPadded := pkcs7Pad(plain, blockSize)

	iv := make([]byte, blockSize)
	if _, err := io.ReadFull(rand.Reader, iv); err != nil {
		return nil, err
	}

	ciphertext := make([]byte, len(plainPadded))
	mode := cipher.NewCBCEncrypter(block, iv)
	mode.CryptBlocks(ciphertext, plainPadded)

	return append(iv, ciphertext...), nil
}

// AES CBC 解密
func AesDecryptCBC(ciphertextWithIV, keyVal []byte) ([]byte, error) {
	key := NormalizeAESKey(keyVal)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	blockSize := block.BlockSize()
	if len(ciphertextWithIV) < blockSize {
		return nil, errors.New("ciphertext too short")
	}

	iv := ciphertextWithIV[:blockSize]
	ciphertext := ciphertextWithIV[blockSize:]
	if len(ciphertext)%blockSize != 0 {
		return nil, errors.New("ciphertext not a multiple of block size")
	}

	mode := cipher.NewCBCDecrypter(block, iv)
	plainPadded := make([]byte, len(ciphertext))
	mode.CryptBlocks(plainPadded, ciphertext)

	return pkcs7Unpad(plainPadded, blockSize)
}

// ========== GCM 模式部分 ==========

// AES GCM 加密
func AesEncryptGCM(plain, keyVal []byte) ([]byte, error) {
	key := NormalizeAESKey(keyVal)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	ciphertext := gcm.Seal(nil, nonce, plain, nil)
	return append(nonce, ciphertext...), nil
}

// AES GCM 解密
func AesDecryptGCM(ciphertextWithNonce, keyVal []byte) ([]byte, error) {
	key := NormalizeAESKey(keyVal)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonceSize := gcm.NonceSize()
	if len(ciphertextWithNonce) < nonceSize {
		return nil, errors.New("ciphertext too short")
	}

	nonce := ciphertextWithNonce[:nonceSize]
	ciphertext := ciphertextWithNonce[nonceSize:]

	return gcm.Open(nil, nonce, ciphertext, nil)
}

// ========== 示例 ==========
func mainAes() {
	key := []byte("example key 1234example key 1234") // 32 bytes AES-256
	data := []byte("这是测试明文")

	// CBC
	cipherCBC, _ := AesEncryptCBC(data, key)
	plainCBC, _ := AesDecryptCBC(cipherCBC, key)
	fmt.Printf("CBC decrypted: %s\n", plainCBC)

	// GCM
	cipherGCM, _ := AesEncryptGCM(data, key)
	plainGCM, _ := AesDecryptGCM(cipherGCM, key)
	fmt.Printf("GCM decrypted: %s\n", plainGCM)
}
