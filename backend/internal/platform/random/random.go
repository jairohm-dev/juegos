package random

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"math/big"
)

// Alfabeto sin caracteres ambiguos (0, O, I, 1, l).
const roomCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// RoomCode genera un código corto criptográficamente aleatorio.
func RoomCode(length int) (string, error) {
	if length <= 0 {
		length = 6
	}
	max := big.NewInt(int64(len(roomCodeAlphabet)))
	out := make([]byte, length)
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		out[i] = roomCodeAlphabet[n.Int64()]
	}
	return string(out), nil
}

// Token URL-safe (para invitaciones, refresh tokens, etc).
func URLToken(byteLen int) (string, error) {
	if byteLen <= 0 {
		byteLen = 32
	}
	b := make([]byte, byteLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// HexToken hexadecimal (CSRF, fingerprints sintéticos).
func HexToken(byteLen int) (string, error) {
	b := make([]byte, byteLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Pick toma N índices únicos en [0, total).  Selección Fisher–Yates parcial.
func Pick(n, total int) ([]int, error) {
	if n > total || n <= 0 {
		return nil, nil
	}
	pool := make([]int, total)
	for i := range pool {
		pool[i] = i
	}
	for i := 0; i < n; i++ {
		j, err := rand.Int(rand.Reader, big.NewInt(int64(total-i)))
		if err != nil {
			return nil, err
		}
		idx := int(j.Int64()) + i
		pool[i], pool[idx] = pool[idx], pool[i]
	}
	return pool[:n], nil
}

// NumericPIN devuelve un PIN numérico de longitud n.
func NumericPIN(n int) (string, error) {
	if n <= 0 {
		n = 4
	}
	max := big.NewInt(10)
	out := make([]byte, n)
	for i := 0; i < n; i++ {
		d, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		out[i] = byte('0' + d.Int64())
	}
	return string(out), nil
}
