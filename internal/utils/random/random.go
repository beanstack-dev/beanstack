package random

import "math/rand"

var alphaNum = []rune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVXYZ0123456789")

func AlphaNumeric(length int) string {
	b := make([]rune, length)
	for i := range b {
		b[i] = alphaNum[rand.Intn(len(alphaNum))]
	}

	return string(b)
}
