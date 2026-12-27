package cloud

import (
	"crypto/rand"
	"encoding/hex"
)

// PublicLink issues a stable, revocable link to exactly one indexed file.
// It is never called by the indexer or by an anonymous request.
func (s *Store) PublicLink(uid, fileID int64) (string, error) {
	if !s.Allowed(uid, false) {
		return "", ErrDenied
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(secret[:])
	_, err := s.db.Exec(`INSERT INTO public_links(file_id, token)
		SELECT id, ? FROM files WHERE id=? AND (?=? OR EXISTS(SELECT 1 FROM users WHERE id=?))
		ON CONFLICT(file_id) DO NOTHING`, token, fileID, uid, s.owner, uid)
	if err != nil {
		return "", err
	}
	err = s.db.QueryRow(`SELECT token FROM public_links WHERE file_id=?
		AND (?=? OR EXISTS(SELECT 1 FROM users WHERE id=?))`, fileID, uid, s.owner, uid).Scan(&token)
	if err != nil {
		return "", err
	}
	return token, nil
}

func (s *Store) ResolvePublicLink(token string) (int64, error) {
	if len(token) != 64 {
		return 0, ErrDenied
	}
	if _, err := hex.DecodeString(token); err != nil {
		return 0, ErrDenied
	}
	var id int64
	if err := s.db.QueryRow("SELECT file_id FROM public_links WHERE token=?", token).Scan(&id); err != nil {
		return 0, ErrDenied
	}
	return id, nil
}

// Revocation applies to anonymous requests after revocation; it does not delete files.
func (s *Store) RevokePublicLink(uid, fileID int64) error {
	if !s.Owner(uid) {
		return ErrDenied
	}
	_, err := s.db.Exec("DELETE FROM public_links WHERE file_id=?", fileID)
	return err
}
