package server

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"stellaweft/internal/shared"
)

// Keep the sole SQLite connection free while the browser waits. Only an
// opaque revision of accessible spaces travels over the event stream.
func streamWebEvents(db *sql.DB, w http.ResponseWriter, r *http.Request, sid int64) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	control := http.NewResponseController(w)
	last := r.Header.Get("Last-Event-ID")
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	var heartbeat time.Time
	for {
		var signature string
		err := db.QueryRowContext(r.Context(), `SELECT (
 SELECT json_group_array(json_array(m.space,(SELECT max(id) FROM events WHERE space=m.space)) ORDER BY m.space)
 FROM members m WHERE m.project=c.project AND m.active
 ) FROM web_sessions s JOIN credentials c ON s.credential=c.id
 WHERE s.id=? AND s.expires>? AND c.revoked=0`, sid, time.Now().Unix()).Scan(&signature)
		if errors.Is(err, sql.ErrNoRows) {
			io.WriteString(w, "event: revoked\ndata: {}\n\n")
			control.Flush()
			return
		}
		if err != nil {
			return
		}
		revision := fmt.Sprintf("%x", shared.Digest(signature)[:12])
		if revision != last || time.Since(heartbeat) >= 15*time.Second {
			// Bound each write rather than the lifetime of the stream.
			control.SetWriteDeadline(time.Now().Add(30 * time.Second))
			if last != "" && revision != last {
				_, err = fmt.Fprintf(w, "id: %s\ndata: {\"updates\":true}\n\n", revision)
			} else {
				_, err = fmt.Fprintf(w, "id: %s\n: connected\n\n", revision)
			}
			if err != nil || control.Flush() != nil {
				return
			}
			last = revision
			heartbeat = time.Now()
		}
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
	}
}
