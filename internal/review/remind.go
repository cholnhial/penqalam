package review

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/cholnhial/penqalam/internal/auth"
	"github.com/cholnhial/penqalam/internal/httpx"
	"github.com/cholnhial/penqalam/internal/mail"
	"github.com/cholnhial/penqalam/internal/secret"
)

const (
	prepareAhead = 15 * time.Minute // how long before their hour a reader's questions are prepared
	lateBy       = 3 * time.Hour    // how late a reminder may still go; after that, the next day
	dailyUntil   = 3                // reminders ignored before they turn weekly
	pausedAt     = 7                // and before they pause until the next review
	sendFailures = 3                // in a row, before a round gives up
	sendTimeout  = 45 * time.Second
	stopContext  = "review-unsubscribe"
)

// Sender sends an email. *mail.Mailer is one.
type Sender interface {
	SendWith(ctx context.Context, to, name string, data any, headers map[string]string) error
}

// Reminders is what sending them needs. PerDay leaves the rest of the mail plan's daily
// allowance to sign-ups and passwords; 0 turns reminders off.
type Reminders struct {
	Mail    Sender
	Box     *secret.Box // seals the unsubscribe links
	BaseURL string
	PerDay  int
}

// PerDay reads REVIEW_EMAILS_PER_DAY. Unset means 100, half of what Mailjet's free plan sends in
// a day; so does a value that isn't a number, rather than stopping the site.
func PerDay(setting string) int {
	setting = strings.TrimSpace(setting)
	n, err := strconv.Atoi(setting)
	if err != nil || n < 0 {
		if setting != "" {
			log.Printf("review: REVIEW_EMAILS_PER_DAY isn't a number; using 100")
		}
		return 100
	}
	return n
}

// UseReminders lets readers ask for reminders. Call it before serving.
func (s *Service) UseReminders(r Reminders) { s.reminders = r }

func (s *Service) remindersOn() bool { return s.reminders.PerDay > 0 }

// untilCheck is the time until just after the next multiple of every on the clock, so that a
// reminder leaves on the hour whenever the server was started.
func untilCheck(now time.Time, every time.Duration) time.Duration {
	return now.Truncate(every).Add(every + time.Second).Sub(now)
}

var address = regexp.MustCompile(`[^\s<>"]+@[^\s<>"]+`)

// RunReminders sends the reminders that are due, now and at every multiple of interval on the
// clock, until ctx ends.
func (s *Service) RunReminders(ctx context.Context, interval time.Duration) {
	for {
		s.remind(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(untilCheck(s.now(), interval)):
		}
	}
}

// remind is one round. Reader ids and counts are logged, never addresses or questions.
func (s *Service) remind(ctx context.Context) {
	if !s.remindersOn() {
		return
	}
	list, err := s.store.reminded(ctx)
	if err != nil {
		log.Printf("review: reminders: %v", err)
		return
	}
	places, err := s.places(ctx, list)
	if err != nil {
		log.Printf("review: reminders: %v", err)
		return
	}
	sent, failed := 0, 0
	for _, r := range list {
		if ctx.Err() != nil || failed == sendFailures {
			break
		}
		at := r.next(s.now())
		ahead := at.Sub(s.now())
		if ahead > prepareAhead || !r.dueOn(at) {
			continue
		}
		today, err := s.today(ctx, r.userID, false, later(at, s.now()))
		if err != nil {
			log.Printf("review: reminder for reader %d: %v", r.userID, err)
			continue
		}
		if today.DoneToday > 0 {
			continue
		}
		if ahead > 0 || len(today.Items) == 0 { // the next check sends it, if there's something by then
			s.prepareIfNeeded(ctx, r.userID)
			continue
		}
		now := s.now()
		day := now.UTC().Format(time.DateOnly)
		if places != nil && !places[r.userID] {
			s.logFull(day)
			continue
		}
		// Counted before it's sent, so a restart can't send it twice.
		switch err := s.store.claimReminder(ctx, r, day, s.reminders.PerDay, now.Unix()); {
		case errors.Is(err, errNotFound): // turned off a moment ago
			continue
		case errors.Is(err, errFull):
			s.logFull(day)
			logSent(sent)
			return
		case err != nil:
			log.Printf("review: reminder for reader %d: %v", r.userID, err)
			continue
		}
		if err := s.sendReminder(ctx, r, today); err != nil {
			failed++
			if errors.Is(err, mail.ErrUnavailable) { // nobody else's would go either: the next round tries again
				log.Printf("review: reminders wait: %s", address.ReplaceAllString(err.Error(), "[address]"))
				if err := s.store.unclaimReminder(context.WithoutCancel(ctx), r, day, now.Unix()); err != nil {
					log.Printf("review: reminder for reader %d: %v", r.userID, err)
				}
				break
			}
			// Mail servers quote the address in their answers.
			log.Printf("review: reminder for reader %d not sent: %s", r.userID, address.ReplaceAllString(err.Error(), "[address]"))
			if err := s.store.unsentReminder(context.WithoutCancel(ctx), r.userID); err != nil {
				log.Printf("review: reminder for reader %d: %v", r.userID, err)
			}
			continue
		}
		sent, failed = sent+1, 0
	}
	logSent(sent)
}

// places says who gets the emails left today (UTC, as the mail plan counts) when more readers are
// due one than that: those longest without an email or a review, whatever their hour, or the early
// hours would take them all every day. nil = there's one for everybody. A place whose reader
// reviews before their hour goes to the next in line, if their hour isn't over.
func (s *Service) places(ctx context.Context, list []reminded) (map[int64]bool, error) {
	now := s.now()
	y, m, d := now.UTC().Date()
	end := time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC)
	sent, err := s.store.sentOn(ctx, now.UTC().Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	var waiting []reminded
	for _, r := range list {
		if at := r.next(now); at.Before(end) && r.dueOn(at) {
			waiting = append(waiting, r)
		}
	}
	left := s.reminders.PerDay - sent
	if len(waiting) <= left {
		return nil, nil
	}
	out := map[int64]bool{}
	for _, r := range waiting {
		if len(out) >= left {
			break
		}
		today, err := s.today(ctx, r.userID, false, later(r.next(now), now)) // which may be tomorrow, for them
		if err != nil {
			log.Printf("review: reminder for reader %d: %v", r.userID, err)
			continue
		}
		if today.DoneToday == 0 && len(today.Items) > 0 {
			out[r.userID] = true
		}
	}
	return out, nil
}

func (s *Service) logFull(day string) {
	if s.fullDay != day {
		s.fullDay = day
		log.Printf("review: more readers are due a reminder today than the %d allowed, so they take turns; a bigger mail plan allows a higher REVIEW_EMAILS_PER_DAY", s.reminders.PerDay)
	}
}

func logSent(n int) {
	if n > 0 {
		log.Printf("review: reminders sent: %d", n)
	}
}

func (s *Service) sendReminder(ctx context.Context, r reminded, today *session) error {
	it, base := today.Items[0], s.reminders.BaseURL
	token, err := s.reminders.Box.Seal([]byte(r.account()), stopContext)
	if err != nil {
		return err
	}
	stop := "?token=" + base64.RawURLEncoding.EncodeToString(token)
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	return s.reminders.Mail.SendWith(ctx, r.email, mail.ReviewReminder, mail.ReminderData{
		Title:       it.Book.Title,
		Authors:     strings.Join(it.Book.Authors, ", "),
		Question:    it.Question,
		More:        len(today.Items) - 1,
		Hour:        hourName(r.hour),
		URL:         fmt.Sprintf("%s/review?q=%d", base, it.QuestionID),
		SettingsURL: base + "/settings?show=reminders",
		StopURL:     base + "/unsubscribe" + stop,
	}, map[string]string{ // the mail app's own Unsubscribe button (RFC 8058)
		"List-Unsubscribe":      "<" + base + "/api/review/unsubscribe" + stop + ">",
		"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
	})
}

// next is the reader's hour, on their own clock: today's until lateBy after it, then tomorrow's.
func (r reminded) next(now time.Time) time.Time {
	local := now.In(location(r.zone))
	y, m, d := local.Date()
	at := time.Date(y, m, d, r.hour, 0, 0, 0, local.Location())
	if now.Sub(at) >= lateBy {
		at = time.Date(y, m, d+1, r.hour, 0, 0, 0, local.Location())
	}
	return at
}

func hourName(h int) string {
	switch {
	case h == 0:
		return "midnight"
	case h < 12:
		return fmt.Sprintf("%d am", h)
	case h == 12:
		return "noon"
	default:
		return fmt.Sprintf("%d pm", h-12)
	}
}

// reminded is a reader who asked for reminders.
type reminded struct {
	userID, created int64
	email, zone     string
	hour, ignored   int
	emailedAt       int64
}

// account names the reader in an unsubscribe link. The date is there because a deleted
// account's number can be given to a new one.
func (r reminded) account() string { return fmt.Sprintf("%d|%d", r.userID, r.created) }

// dueOn: once a day; weekly after a few they ignored.
func (r reminded) dueOn(at time.Time) bool {
	gap := 1
	if r.ignored >= dailyUntil {
		gap = 7
	}
	return !date(time.Unix(r.emailedAt, 0), r.zone).AddDate(0, 0, gap).After(date(at, r.zone))
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// date is the reader's calendar date, to count days by: where clocks change at midnight, a day
// can start at 1 am.
func date(t time.Time, zone string) time.Time {
	y, m, d := t.In(location(zone)).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

var errFull = errors.New("review: today's reminders are sent")

// reminded lists the readers whose reminders are on and not paused, those longest without an
// email or a review first: someone who reviews every day before their hour isn't waiting for one.
func (s store) reminded(ctx context.Context) ([]reminded, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, u.created_at, u.email, r.time_zone, r.email_hour, r.ignored, r.emailed_at
		FROM review_settings r JOIN users u ON u.id = r.user_id
		WHERE r.email_on = 1 AND r.ignored < ? AND u.email_verified_at IS NOT NULL
		ORDER BY max(r.emailed_at, COALESCE((SELECT max(m.created_at) FROM review_marks m WHERE m.user_id = u.id), 0)), u.id`, pausedAt)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []reminded
	for rows.Next() {
		var r reminded
		if err := rows.Scan(&r.userID, &r.created, &r.email, &r.zone, &r.hour, &r.ignored, &r.emailedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// sentOn is how many reminders have gone on a day (UTC).
func (s store) sentOn(ctx context.Context, day string) (n int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT COALESCE(sum(sent), 0) FROM review_emails WHERE day = ?`, day).Scan(&n)
	return n, err
}

// claimReminder counts the reminder as sent, or gives errFull when the day's are used up.
func (s store) claimReminder(ctx context.Context, r reminded, day string, perDay int, now int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := changed(tx.ExecContext(ctx, `UPDATE review_settings SET emailed_at = ?, ignored = ignored + 1
		WHERE user_id = ? AND email_on = 1 AND emailed_at = ?`, now, r.userID, r.emailedAt)); err != nil {
		return err
	}
	err = changed(tx.ExecContext(ctx, `INSERT INTO review_emails (day, sent) VALUES (?, 1)
		ON CONFLICT (day) DO UPDATE SET sent = sent + 1 WHERE sent < ?`, day, perDay))
	if errors.Is(err, errNotFound) {
		return errFull
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// changed turns a write that touched nothing into errNotFound.
func changed(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, errNotFound)
	}
	return nil
}

// unclaimReminder takes back a claim made at now, for a reminder that certainly wasn't sent.
func (s store) unclaimReminder(ctx context.Context, r reminded, day string, now int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE review_settings SET emailed_at = ?, ignored = max(ignored - 1, 0)
		WHERE user_id = ? AND emailed_at = ?`, r.emailedAt, r.userID, now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE review_emails SET sent = max(sent - 1, 0) WHERE day = ?`, day); err != nil {
		return err
	}
	return tx.Commit()
}

// unsentReminder: one that may not have arrived wasn't ignored. It isn't tried again that day.
func (s store) unsentReminder(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE review_settings SET ignored = max(ignored - 1, 0) WHERE user_id = ?`, userID)
	return err
}

type reminderSettings struct {
	Available bool `json:"available"` // this server sends reminders
	EmailOn   bool `json:"emailOn"`
	Hour      int  `json:"hour"`
	Paused    bool `json:"paused"` // too many ignored; the next review starts them again
	Offer     bool `json:"offer"`  // not asked yet whether they'd like them
}

func (s *Service) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	out := reminderSettings{Available: s.remindersOn(), Hour: 8}
	var ignored int
	var hidden bool
	err := s.store.db.QueryRowContext(r.Context(), `SELECT email_on, email_hour, ignored, offer_hidden FROM review_settings WHERE user_id = ?`,
		auth.UserFrom(r.Context()).ID).Scan(&out.EmailOn, &out.Hour, &ignored, &hidden)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		httpx.Internal(w, "review: settings", err)
		return
	}
	out.Paused = out.EmailOn && ignored >= pausedAt
	out.Offer = out.Available && !out.EmailOn && !hidden
	httpx.JSON(w, http.StatusOK, out)
}

// settingsChange is any of a reader's settings; nil leaves one as it is.
type settingsChange struct {
	TimeZone  *string `json:"timeZone"`
	EmailOn   *bool   `json:"emailOn"`
	Hour      *int    `json:"hour"`
	HideOffer bool    `json:"hideOffer"`
}

func (s *Service) handleSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsChange
	if !httpx.Decode(w, r, &in) {
		return
	}
	if in == (settingsChange{}) {
		invalid(w, "Choose what to change.")
		return
	}
	if z := in.TimeZone; z != nil {
		if _, err := time.LoadLocation(*z); err != nil || *z == "" || *z == "Local" || len(*z) > 64 {
			httpx.Error(w, http.StatusBadRequest, "bad_time_zone", "We don't know that time zone.")
			return
		}
	}
	if in.Hour != nil && (*in.Hour < 0 || *in.Hour > 23) {
		invalid(w, "Choose an hour of the day.")
		return
	}
	if err := s.store.changeSettings(r.Context(), auth.UserFrom(r.Context()).ID, in); err != nil {
		httpx.Internal(w, "review: settings", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// changeSettings. Turning reminders on, or choosing their hour, also starts them afresh; and
// whoever has turned them on needn't be offered them again.
func (s store) changeSettings(ctx context.Context, userID int64, in settingsChange) error {
	on := in.EmailOn != nil && *in.EmailOn
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO review_settings (user_id) VALUES (?)`, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE review_settings SET
			time_zone = COALESCE(?, time_zone), email_on = COALESCE(?, email_on), email_hour = COALESCE(?, email_hour),
			ignored = CASE WHEN ? THEN 0 ELSE ignored END, offer_hidden = offer_hidden OR ?
		WHERE user_id = ?`, in.TimeZone, in.EmailOn, in.Hour, on || in.Hour != nil, on || in.HideOffer, userID); err != nil {
		return err
	}
	return tx.Commit()
}

// handleUnsubscribe turns reminders off for whoever the link was sent to, signed in or not. It
// serves our page and the mail app's own button, whose request comes from elsewhere and has no
// cookie; the sealed token is the permission.
func (s *Service) handleUnsubscribe(w http.ResponseWriter, r *http.Request) {
	if !s.limits.Allow("unsubscribe|"+httpx.ClientIP(r), time.Second, 60, s.now()) {
		httpx.TooMany(w)
		return
	}
	var userID, created int64
	sealed, err := base64.RawURLEncoding.DecodeString(r.URL.Query().Get("token"))
	if err == nil && s.reminders.Box != nil {
		var who []byte
		if who, err = s.reminders.Box.Open(sealed, stopContext); err == nil {
			_, err = fmt.Sscanf(string(who), "%d|%d", &userID, &created)
		}
	}
	if err != nil || userID == 0 {
		httpx.Error(w, http.StatusBadRequest, "bad_link", "This link isn't complete. Try the one in your latest reminder, or turn reminders off in Settings.")
		return
	}
	if _, err := s.store.db.ExecContext(r.Context(), `UPDATE review_settings SET email_on = 0
		WHERE user_id = (SELECT id FROM users WHERE id = ? AND created_at = ?)`, userID, created); err != nil {
		httpx.Internal(w, "review: unsubscribe", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleUnsubscribeLink: opening the link changes nothing, as mail scanners open links too.
func (s *Service) handleUnsubscribeLink(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/unsubscribe?token="+url.QueryEscape(r.URL.Query().Get("token")), http.StatusSeeOther)
}
