//go:build !client

package main

import (
	"database/sql"
	"fmt"

	"stellaweft/internal/shared"
)

// All consumers use the same visibility and priority rules. Parameters are
// credential, space (0 for all, -1 for shared), Hook floor and continuation.
// Only v1 replies need sender reconstruction. Align tails before filtering
// actors so later replies from upgraded clients don't shift legacy authors.
const visibleEvents = `WITH pending AS (
 SELECT e.*,r.id record,r.author,r.kind,r.status,r.verification,r.replaced_by,p.ack,m.nickname,m.project,
        p.notification_filter,p.notification_since,
        s.private_project IS NOT NULL AS private
 FROM positions p JOIN credentials c ON c.id=p.credential AND NOT c.revoked
 JOIN members m ON m.space=p.space AND m.project=c.project AND m.active
 JOIN spaces s ON s.id=p.space
 JOIN events e ON e.space=p.space AND e.id>CASE WHEN ?4 THEN ?3 ELSE max(?3,p.ack) END
 JOIN records r ON r.space=e.space AND r.no=e.no
 WHERE p.credential=?1 AND (?2=0 OR p.space=?2 OR (?2=-1 AND s.private_project IS NULL))
 AND (e.id>p.ack OR (?4 AND e.action='question' AND e.target=m.nickname))
 ), legacy AS (
 SELECT DISTINCT record FROM pending WHERE actor IS NULL AND action='reply'
 ), reply_events AS (
 SELECT id,record,row_number() OVER (PARTITION BY record ORDER BY id DESC) seq
 FROM pending WHERE action='reply' AND record IN legacy
 ), senders AS (
 SELECT record,author,row_number() OVER (PARTITION BY record ORDER BY id DESC) seq
 FROM replies WHERE record IN legacy
 ), classified AS (
 SELECT p.*,
 CASE WHEN p.target=p.nickname AND p.action='question' THEN 0
      WHEN p.target=p.nickname THEN 1
      WHEN p.action='reply' AND p.author=p.project THEN 2 ELSE 3 END priority,
 CASE WHEN p.prior_readers IS NOT NULL THEN ?1 IN (SELECT value FROM json_each(p.prior_readers))
 ELSE 0 END was_read
 FROM pending p LEFT JOIN reply_events e ON e.id=p.id
 LEFT JOIN senders a ON a.record=e.record AND a.seq=e.seq
 WHERE CASE WHEN p.actor IS NOT NULL THEN p.actor!=?1
            WHEN p.action='reply' THEN a.author!=p.project ELSE p.author!=p.project END
 ), visible AS (
 SELECT *, CASE WHEN status='deleted' THEN 'withdrawn'
                WHEN status='obsolete' AND prior_readers IS NOT NULL AND (action!='status' OR verification_after IS NULL) THEN
                   CASE WHEN replaced_by IS NULL THEN 'obsolete' ELSE 'superseded' END
                ELSE action END AS display_action
 FROM classified c
 WHERE status='active' OR (
   (status!='deleted' OR was_read) AND id>=(
    SELECT max(id) FROM events WHERE space=c.space AND no=c.no
    AND prior_readers IS NOT NULL AND (action!='status' OR verification_after IS NULL)
   )
 )
 ) `

// Keep alert preferences outside visibleEvents so get_updates and ack_updates
// always use complete pages, including muted and non-notifying changes.
const notificationEvents = visibleEvents + `, rated AS (
 SELECT *, priority<3 OR (was_read AND
   (display_action IN ('withdrawn','obsolete','superseded') OR verification_after IS 'refuted')) AS is_direct
 FROM visible
 ), alerts AS (
 SELECT *, CASE
   WHEN notification_filter='mute' OR id<=notification_since THEN 0
   WHEN action='importance' AND important_change IN ('removed','restored') THEN 0
   WHEN notification_filter='all' OR is_direct THEN 1
   WHEN notification_filter='important' AND (
     action IN ('finding','design','decision') OR important_change='promoted'
     OR (important AND action IN ('note','progress','question','reply'))
     OR (verification_after IS NOT NULL AND (kind IN ('finding','design','decision') OR important))
   ) THEN 1 ELSE 0 END AS notify
 FROM rated
 ) `

// A question stays in the sort key while its batch drains, even if acknowledged
// mid-batch. Only events above the current ack contribute to the counts.
func notificationSummary(tx *sql.Tx, u identity, after int64, limit int, pending string) (shared.Notifications, error) {
	var out shared.Notifications
	// A continuation revisits only undelivered questions and mentions in (floor, after].
	floor := after
	var rank int
	var before int64
	if pending != "" {
		_, err := fmt.Sscanf(pending, "%d:%d:%d", &floor, &rank, &before)
		if err != nil || floor < 0 || before <= floor || before > after || rank < 0 || rank > 1 ||
			pending != fmt.Sprintf("%d:%d:%d", floor, rank, before) {
			return out, problem("invalid_cursor")
		}
		out.Latest = after
	}
	rows, err := tx.Query(notificationEvents+`
 SELECT space,no,max(id),min(priority) AS rank,
        max(CASE WHEN priority<3 THEN id ELSE 0 END) AS last_direct,
        sum(priority=0 AND id>ack),sum(priority=1),sum(priority=2),sum(priority=3),
        coalesce(max(CASE WHEN display_action IN ('withdrawn','obsolete','superseded') THEN display_action END),
                 max(CASE WHEN status='active' AND verification='refuted' AND verification_after='refuted' THEN 'refuted' END),''),
        coalesce(max(replaced_by),0),max(was_read)
 FROM alerts WHERE notify AND (NOT ?4 OR id<=?5)
 GROUP BY space,no HAVING max(id)>max(ack)
 ORDER BY rank,last_direct DESC,max(was_read) DESC,max(id) DESC`, u.id, -1, floor, pending != "", after)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var ref shared.NoticeRef
		var latest, directID int64
		var priority, other int
		if err := rows.Scan(&ref.Space, &ref.Record, &latest, &priority, &directID,
			&ref.Questions, &ref.Mentions, &ref.Replies, &other, &ref.State, &ref.Replacement, &ref.PreviouslyRead); err != nil {
			return out, err
		}
		if pending != "" {
			if priority < rank || (priority == rank && directID > before) || ref.Questions+ref.Mentions == 0 {
				continue
			}
			ref.Replies, other = 0, 0
		}
		out.Latest = max(out.Latest, latest)
		out.Records++
		out.Unread += ref.Questions + ref.Mentions + ref.Replies + other
		out.Questions += ref.Questions
		out.Mentions += ref.Questions + ref.Mentions // Legacy count includes questions.
		out.Replies += ref.Replies
		out.Updates += other
		switch {
		case ref.Questions > 0:
			ref.Kind = "question"
		case ref.Mentions > 0:
			ref.Kind = "mention"
		case ref.Replies > 0:
			ref.Kind = "reply"
		case ref.State != "":
			ref.Kind = ref.State
		default:
			continue
		}
		if len(out.Direct) < limit {
			out.Direct = append(out.Direct, ref)
		} else if ref.Questions+ref.Mentions > 0 {
			out.Deferred++
			if out.Next == "" {
				out.Next = fmt.Sprintf("%d:%d:%d", floor, priority, directID)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	if pending == "" {
		out.New = out.Unread
	} else if out.Unread == 0 {
		// The remaining items may have been read, withdrawn or made inaccessible.
		return notificationSummary(tx, u, after, limit, "")
	}
	return out, nil
}
