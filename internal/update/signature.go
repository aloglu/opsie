package update

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"slices"
)

// signers are the keys a release can be signed with, as in an SSH public key
// file. install.sh has the same ones. To go over to another key, release once
// with both here, signed with the old one: an opsie only takes what's signed
// with a key it knows.
var signers = []string{
	"AAAAC3NzaC1lZDI1NTE5AAAAIAko7Cu6rqEkb3uLmM3/g5CqPzYmNcJPhoB3qsuzetQn",
}

// signedFor is what the signature says it's for, so that one the same key made
// for something else, such as a commit, doesn't do.
const signedFor = "opsie-release"

var errSignature = errors.New("the release isn't signed by opsie's author, so it wasn't installed")

// checkSignature checks a signature made with `ssh-keygen -Y sign`. The format
// is in OpenSSH's PROTOCOL.sshsig.
func checkSignature(message, signature []byte) error {
	block, _ := pem.Decode(signature)
	if block == nil || block.Type != "SSH SIGNATURE" {
		return errSignature
	}
	const magic = "SSHSIG"
	rest, ok := bytes.CutPrefix(block.Bytes, []byte(magic+"\x00\x00\x00\x01"))
	if !ok {
		return errSignature
	}
	var f [5][]byte // the key, what it's for, nothing, the hash, the signature
	for i := range f {
		if f[i], rest, ok = field(rest); !ok {
			return errSignature
		}
	}
	key, purpose, reserved, hash, sig := f[0], f[1], f[2], f[3], f[4]
	if string(purpose) != signedFor || !slices.Contains(signers, base64.StdEncoding.EncodeToString(key)) {
		return errSignature
	}
	var sum []byte
	switch string(hash) {
	case "sha512":
		s := sha512.Sum512(message)
		sum = s[:]
	case "sha256":
		s := sha256.Sum256(message)
		sum = s[:]
	default:
		return errSignature
	}
	public, ok := ed25519Part(key, ed25519.PublicKeySize)
	if !ok {
		return errSignature
	}
	raw, ok := ed25519Part(sig, ed25519.SignatureSize)
	if !ok {
		return errSignature
	}
	signed := []byte(magic)
	for _, part := range [][]byte{purpose, reserved, hash, sum} {
		signed = appendField(signed, part)
	}
	if !ed25519.Verify(public, signed, raw) {
		return errSignature
	}
	return nil
}

// ed25519Part is a key or a signature without the name of its kind.
func ed25519Part(b []byte, size int) ([]byte, bool) {
	kind, rest, ok := field(b)
	if !ok || string(kind) != "ssh-ed25519" {
		return nil, false
	}
	part, rest, ok := field(rest)
	return part, ok && len(part) == size && len(rest) == 0
}

// field takes the first of SSH's strings off b: its length, and then it.
func field(b []byte) (first, rest []byte, ok bool) {
	if len(b) < 4 {
		return nil, nil, false
	}
	n := uint64(binary.BigEndian.Uint32(b))
	if b = b[4:]; uint64(len(b)) < n {
		return nil, nil, false
	}
	return b[:n], b[n:], true
}

func appendField(b, part []byte) []byte {
	return append(binary.BigEndian.AppendUint32(b, uint32(len(part))), part...)
}
