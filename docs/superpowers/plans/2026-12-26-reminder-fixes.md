# Reminder email: fixes from the independent review

## Context

Stages 9.3 and 9.4 are live (`d23c0ab`). The independent review found nothing critical, but some faults in the reminder. The first matters most before tomorrow's email test: if Mailjet can't be reached for a moment, a reader loses that day's reminder, or a whole week's if theirs have turned weekly. The command to force a reminder is dropped (Chol).

## Fixes

1. **A connection problem no longer costs a reminder** (`internal/mail/transport.go`, `internal/review/remind.go`)
   - Failures before a recipient is named (dial, greeting, STARTTLS, login) return an error wrapping a new `mail.ErrUnavailable`. Nothing can have been delivered.
   - On it, the loop gives everything back in one transaction (`emailed_at`, `ignored`, the day's count) and ends the round, as nobody else's would go either. The next round, 15 minutes later, tries again within the 3-hour window.
   - Any other failure stays as now: no second try that day. The email may have arrived, and one bad address mustn't be retried all morning ahead of others.
2. **A delivered email is never logged as failed** (`transport.go`): once the server accepts the message, an error from `QUIT` is ignored. This also helps sign-up and password emails.
3. **No skipped day where clocks change at midnight**, as in Cairo and Beirut (`reminded.due`): compare calendar dates, not times.
4. **An unknown time zone no longer blocks reminders** (`setReminders` in `web/src/lib/review.ts`): on `bad_time_zone`, save again without the zone. The server keeps the last zone it knew, or UTC. A short message says the hour may be off.
5. **Privacy is complete** (`web/src/lib/book/content.ts`): "If you ask for reminders, also the hour you chose, when the last one was sent and how many have gone since your last review." The "No thanks" answer is covered by adding "and whether you've answered our offer of reminders".
6. **Classic Outlook** (`templates/layout.html`, `review_reminder.html`): a fixed 520 px table in an Outlook-only comment, and `mso-padding-alt` on the button's cell. Other mail apps ignore both, so nothing changes elsewhere.

## Not now

**Fair turns once more than 100 readers are due in a day.** Those with early hours would use up the limit every day. It can't happen at today's size, and raising the Mailjet plan and `REVIEW_EMAILS_PER_DAY` avoids it. The README gets one line: raise the limit before daily reminders come near it.

## Order
Tests first, then one local commit with a journal entry. Delete the reviewer's scratch file (`/tmp/tmp.3lLEOmcmKl/main.go`) after looking at it. **Pushing waits for Chol's word**, ideally before tomorrow's test.

## Verification
- **Go tests:**
  - `ErrUnavailable` from a closed port and from a server without STARTTLS, but not from a refused recipient (fake SMTP server, as in `TestSMTPRequiresSTARTTLS`)
  - after an unavailable round, the count and `emailed_at` are as before, only one try was made, and the next round sends, for daily and weekly readers
  - a refused recipient isn't retried that day (`TestReminderFails` still passes)
  - a connection dropped after acceptance counts as sent
  - Cairo on 1 May 2027 and Beirut on 29 March 2027 are due
- **Web test:** `setReminders` saves again without the zone on `bad_time_zone`, and only then.
- **Email:** rendered again in Chrome at 320, 390 and 640 px, and compared with today's screenshots. Outlook itself can't be tested here.
- `go vet`, all Go tests, `go test -race ./internal/review`, `npm run check`, vitest; Privacy checked on phone and desktop.
- **After the push:** health and version, then tomorrow's real email: how it reads, whether Gmail shows Unsubscribe, and the server log.
