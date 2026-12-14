package forum

import (
	"crypto/sha256"
	"encoding/hex"
)

// The browser resubmits the same command if it missed the first response.
type CommandID string

func (f Forum) NewCommandID() CommandID { return CommandID(f.newID()) }

func (id CommandID) valid() bool {
	if len(id) < 16 || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			continue
		}
		return false
	}
	return true
}

// Scope replay to the author. The entity itself is the receipt, so creating it
// and recording the command require just one atomic CouchDB document write.
func (id CommandID) entityID(author UserID) string {
	digest := sha256.Sum256([]byte(string(author) + "\x00" + string(id)))
	return hex.EncodeToString(digest[:])
}
