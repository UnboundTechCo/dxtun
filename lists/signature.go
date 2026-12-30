package lists

import (
	"bytes"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"errors"
)

// ErrUnsigned is a list that none of the signers signed as it is.
var ErrUnsigned = errors.New("the list has no signature of ours")

// signature begins the last line.
var signature = []byte("signature ")

// verify is the part of content that is signed, everything before the last
// line, once one of signers has signed it.
func verify(content []byte, signers []*rsa.PublicKey) ([]byte, error) {
	body := bytes.TrimSuffix(content, []byte("\n"))
	end := bytes.LastIndexByte(body, '\n') + 1
	encoded, found := bytes.CutPrefix(body[end:], signature)
	if !found {
		return nil, ErrUnsigned
	}
	given, err := base64.StdEncoding.DecodeString(string(encoded))
	if err != nil {
		return nil, ErrUnsigned
	}
	hash := sha256.Sum256(content[:end])
	for _, signer := range signers {
		if rsa.VerifyPKCS1v15(signer, crypto.SHA256, hash[:], given) == nil {
			return content[:end], nil
		}
	}
	return nil, ErrUnsigned
}
