package random

import "math/rand"

var alphaNum = []rune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789")

func AlphaNumeric(length int) string {
	b := make([]rune, length)
	for i := range b {
		b[i] = alphaNum[rand.Intn(len(alphaNum))] //nolint:gosec // Adapter keys name devices; they need no unpredictability.
	}

	return string(b)
}
