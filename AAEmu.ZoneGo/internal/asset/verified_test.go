package asset

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifyAliasUsesWholeSourceAndBoundedIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source")
	data := []byte(strings.Repeat("verified alias\x00", 10000))
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(data))
	for _, digest := range []string{hash, strings.ToUpper(hash)} {
		if err := Verify(path, digest, int64(len(data))); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		path, digest string
		limit        int64
	}{
		{path, hash, int64(len(data) - 1)}, {path, hash, -1}, {path, "bad", int64(len(data))},
		{path, strings.Repeat("0", 64), int64(len(data))}, {path + "missing", hash, int64(len(data))},
	} {
		if Verify(test.path, test.digest, test.limit) == nil {
			t.Fatal("unverified alias admitted", test)
		}
	}
	data[len(data)-1] ^= 1
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if Verify(path, hash, int64(len(data))) == nil {
		t.Fatal("changed tail escaped verification")
	}
}
