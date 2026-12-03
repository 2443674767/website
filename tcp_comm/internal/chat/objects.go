package chat

import (
	"bytes"
	"context"
	"crypto/sha256"
	"io"
	"log"
	"net/http"
	"time"
)

// Offsets are acknowledged only after appendChunk has durably stored the bytes.
// A failed metadata commit can therefore safely overwrite the uncommitted tail.
type objectStore interface {
	putMedia(context.Context, string, string, io.Reader, int64) error
	openMedia(context.Context, string) (io.ReadSeekCloser, time.Time, error)
	finishMedia(context.Context, string, bool) error
	appendChunk(context.Context, fileRecord, []byte) error
	matchesChunk(context.Context, fileRecord, int64, int, [sha256.Size]byte) (bool, error)
	finalize(context.Context, fileRecord) error
	openFile(context.Context, fileRecord) (io.ReadSeekCloser, error)
	removeFile(context.Context, fileRecord) error
}

func (s *Server) saveMedia(w http.ResponseWriter, r *http.Request, message Message, src io.Reader, size int64) {
	ctx := r.Context()
	digest := sha256.New()
	if err := s.objects.putMedia(ctx, message.Media, message.MIME, io.TeeReader(src, digest), size); err != nil {
		s.internalError(w, err)
		return
	}
	saved, err := s.persistMessage(message)
	if err != nil {
		// A timeout can follow a successful commit. MinIO retains the pending
		// marker so the cleaner can resolve the outcome against the database.
		s.internalError(w, err)
		return
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := s.objects.finishMedia(finishCtx, message.Media, saved.Media == message.Media); err != nil {
		// A persistent marker makes cleanup retryable without resending the message.
		log.Printf("media cleanup %s: %v", message.Media, err)
	}
	if saved.Media != message.Media {
		if saved.Kind != message.Kind || saved.MIME != message.MIME || saved.Duration != message.Duration {
			fail(w, http.StatusConflict, "消息 ID 已用于不同内容")
			return
		}
		fd, _, err := s.objects.openMedia(ctx, saved.Media)
		if err != nil {
			s.internalError(w, err)
			return
		}
		defer fd.Close()
		original := sha256.New()
		if _, err = io.Copy(original, fd); err != nil {
			s.internalError(w, err)
			return
		}
		if !bytes.Equal(original.Sum(nil), digest.Sum(nil)) {
			fail(w, http.StatusConflict, "消息 ID 已用于不同内容")
			return
		}
	}
	writeJSON(w, 200, saved)
}
