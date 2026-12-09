package backup

import (
	"os"
	"path/filepath"
	"time"
)

// ReadKeyFile reads an age secret key file and extracts its public keys.
func ReadKeyFile(path string) (secret string, public []string, ok bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", nil, false
	}
	s := string(data)
	return s, PublicKeys(s), true
}

// AppendKey appends a generated or imported age secret key to path, creating
// parent directories with 0700 and the key file with 0600 permissions.
func AppendKey(path, secret, public, note string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	header := "# opsie backup key, " + note + " " + time.Now().Format("2 Jan 2006 15:04") + "\n"
	if public != "" {
		header += "# public key: " + public + "\n"
	}
	_, err = f.WriteString(header + secret + "\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}
