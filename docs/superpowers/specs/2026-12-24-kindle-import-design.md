# Kindle import: design

Status: **approved by Chol 2026-12-24**, with a progress bar in Penqalam's colours and many repeat runs in mind.

## Intent
Readers bring their Kindle books, highlights and notes into Penqalam, and repeat it whenever they like. It should feel close to Readwise: sign in to Amazon once, then one tap.

## Decided by Chol
- The PWA stays the normal way to use Penqalam, for everyone.
- Importing from Kindle, started in Settings, needs an Android app installed from an APK on GitHub Releases.
- No Play Store for now (12-tester rule). Android's install warning is acceptable.
- A progress bar in Penqalam's colours while books are imported.
- Built for bulk imports, run many times as new Kindle books get highlights.
- Downloading data files from Amazon is not good enough as the main experience.

## What the tests showed (2026-12-24)
- A browser on our server was refused by Amazon after the email step. Ruled out.
- An app on Chol's own phone signed in twice and read the whole notebook both times.
- Amazon's highlight IDs were identical in both runs, so repeat syncs can recognise what they have.
- Every highlight has a location; only some have a page number.
- Reading stops when the screen sleeps. Without visible progress, people think they must pick books.

## Approaches
| | What it is | Trade-off |
|---|---|---|
| **A. Small import app (proposed)** | An app that only does Kindle import and sends the notes to the reader's Penqalam account | Small, rarely needs updating. A second icon on the phone |
| B. All of Penqalam in an app | The website inside an app, plus Kindle | One icon, but camera, barcode scanning, downloads and sign-in must all be rebuilt and tested in the app, for something the PWA already does |
| C. Files from Amazon | Data request or Kindle app export | No app, but slow or one book at a time. Fallback if Amazon refuses the app |

## What the reader sees
**First time, in Settings (Android):**
```
KINDLE
Bring in your Kindle books, highlights and notes.
You need the Penqalam Kindle app. Android will warn you because it
isn't from the Play Store.
[ Get the app ]     [ I have it: open ]
```
**The app opens, already linked to their account:**
```
Import into  reader@example.com ?      [ Yes, continue ]
  -> Amazon's own sign-in page
  -> Reading your Kindle notes
     [=======-----------------]  7 of 25 books
     640 highlights so far. Keep this open.
  -> Added 25 books and 2,000 highlights      [ Open Penqalam ]
```
**Next time:** Settings shows "Last synced 24 Dec, 41 new" and **Sync Kindle**, which opens the app and starts. Opening the app directly works too.

- Amazon's book list is never shown. The Amazon page appears only for signing in.
- iPhone and iPad: "Kindle import needs an Android phone for now." Computer: "Open Penqalam on your Android phone to import."

## How it works
```
PWA (Settings) --one-time code--> Kindle app --books and notes--> Penqalam server
                                      |
                            Amazon's site, on the phone
```

### Linking the app to an account
- Settings asks the server for a code: single use, valid 5 minutes, stored as a hash. It opens the app with an `intent://` link naming our package, with the install page as the fallback.
- The app swaps the code for a token that can **only** import Kindle notes. It can't read, change or delete anything else. The server keeps a hash; the app keeps the token in private storage, excluded from backups.
- The app shows which account it is linking to and waits for a yes. Otherwise someone could send a reader a link that files their notes in another account.
- Settings has **Unlink**, which cancels the token at once.

### Amazon sign-in
- Happens on Amazon's page, inside the app. Penqalam's server never receives the password, codes or Amazon session. The app never reads what is typed.
- The session stays on the phone until **Disconnect Kindle**, which signs out of Amazon and deletes the app's cookies and storage. If Amazon asks again, the sign-in page reappears.
- Only `https` Amazon pages open as the main page. No JavaScript bridge is exposed to Amazon's pages. The app describes itself honestly and isn't disguised as Chrome.
- **If Amazon shows its refusal notice, stop, say so plainly, and don't retry or work around it.**

### Reading
- Based on the tested reader: the book list, any further library pages, then each book in turn with a short pause.
- Each book is sent as soon as it is read, so an interruption loses at most one book. Running again is safe.
- **Repeat runs read only what changed.** Amazon's book list carries the day each book was last highlighted. The app sends that list first; the server answers with the books that are new, were changed since they were last read in full, or were highlighted on or after the day of that read (the date has no time, so that day is read again). A missing or unreadable date means the book is read. **Read everything again** is in the app's menu.
- A book counts as read only after all its pages arrived, so an interrupted book is read again.
- The progress bar counts the books being read this time. It shows movement without a number while the list is loading.
- The screen stays awake while reading. Never report zero books as success: an unrecognised page is an error.
- The reading script ships inside the APK and is never downloaded, so what runs is what was released.

### Importing (server)
| Case | Behaviour |
|---|---|
| Already imported | Skipped |
| Text or note changed on Kindle | Updated, unless edited in Penqalam |
| Edited in Penqalam | Penqalam's version stays |
| Deleted in Penqalam (highlight or book) | Stays deleted, except that "Read every book again" brings whole books back |
| Deleted on Kindle | Stays in Penqalam |
| Book already in the library | Matched by Amazon's book ID, then by title and author, and joined |
| New book | Added at once; cover and details fill in from the existing catalogs, a few at a time |
| No text and no note | Skipped and counted in the result |

Highlights without a page show "Location 1234", in the book, search and exports, and sort by location.

## Changes
**Database, `0007_kindle.sql`:** `books.kindle_asin`; `highlights.location`, `kindle_id`, `kindle_hash` (last imported version, to detect edits); `kindle_removed` (what the reader deleted); `kindle_books` (per book: Amazon's last-highlighted date and when it was last read in full); `kindle_links` (hashed codes and tokens, last sync and counts). All erased with the account.

**Server:** new `internal/kindle/` (linking, import, status). `internal/books` shares its catalog lookup and title matching. `internal/highlights` gains location and records deletions. A setting, `KINDLE_IMPORT_USERS`, says who has it: nobody, listed accounts, or everyone. Import requests stay under 1 MB (nginx allows 2 MB).

**Web:** a Kindle section in Settings; location shown in the book and search screens.

**App:** `android/` in this repo. One screen, plain Java, no libraries, Android 8 or later. Name "Penqalam Kindle", package `com.penqalam.kindle`.

**Releases:** a separate GitHub workflow builds and signs the APK when an `android-v*` tag is pushed, and attaches it to a GitHub Release with a checksum. Changes only in `android/` don't redeploy the website. The server knows the oldest app version that still works, and older ones ask the reader to update.

**Words:** Privacy (the Amazon sign-in stays on the phone; what is sent and kept), README, and the non-goals in `notes/ideas/book-highlights/design.md`.

## Needs Chol
- **The signing key.** Created once, kept in GitHub Actions secrets **and** in a safe backup. If it is lost, readers can't update and must uninstall and reinstall.

## Not included
iPhone, automatic background sync, sending changes back to Kindle, documents sent to the Kindle, highlight colours, Play Store.

## Risks
- **Amazon's terms** prohibit automated data gathering. An app on the reader's own phone may still count, and accounts could be affected. It starts with Chol's account only; opening it to others is a separate decision.
- **Amazon can change its page.** Imports stop until a new APK is released and installed. Notes already imported are unaffected.
- **Android's install rules** tighten globally in 2027. Verifying Chol's identity with Google should avoid the stricter steps.

## Stages, each deployed for feedback
1. **7.1 Import:** database, server rules, locations in the web app. Nothing new visible in Settings.
2. **7.2 App:** linking, sign-in, reading and sending, tried on Chol's phone.
3. **7.3 Release:** the Settings section, signed APK on GitHub, Privacy text, on for Chol only.

## How we'll know it works
- Tests for every row of the import table, and that a second identical sync adds nothing.
- Tests that codes work once and expire, that the app's token is refused everywhere except import, and that unlinking stops it at once.
- The reading script tested against a made-up notebook: several pages, notes, no page numbers, an unrecognised page, a refusal. No real highlights go in this public repo.
- On Chol's phone, from the GitHub APK: first import, second sync with 0 new, a deleted highlight stays deleted, an edited one keeps its edit, a sync interrupted halfway recovers, and Disconnect really signs out of Amazon.
