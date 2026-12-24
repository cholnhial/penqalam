# Penqalam Kindle

A small Android app that brings a reader's Kindle books, highlights and notes into their Penqalam library. It does nothing else. Plain Java, one screen, no libraries, Android 8 or later.

| File | What it does |
|---|---|
| `Main.java` | The screen: link, sign in, progress, result |
| `Notebook.java` | Amazon's Kindle notebook in a WebView; signing out |
| `assets/reader.js` | Reads the notebook page. Ships in the APK, never downloaded |
| `Sync.java` | One import: list, plan, read and send each book |
| `Covers.java` | Downloads a book's cover from Amazon's image hosts, on the phone, and shrinks it |
| `Api.java` | Penqalam's `/api/kindle/app/…` |
| `Sites.java` | Amazon's sites, and the only pages the app may open |

## Rules it keeps
- The reader signs in on Amazon's page. The app never looks at what is typed, and Penqalam never receives the password or the Amazon session.
- Amazon's pages get no way to call into the app, and only `https` Amazon pages open. Covers come only from Amazon's image hosts, without cookies.
- The app isn't disguised as another browser. If Amazon shows its refusal notice, it stops at once.
- Its token can only import Kindle notes. Disconnect Kindle signs out of Amazon and erases everything the app kept.

## Build
Needs JDK 17 and the Android SDK's `platforms;android-35` and `build-tools;35.0.0`.

```sh
./build.sh          # out/penqalam-kindle-unsigned.apk
```

`version` holds the version code and name. The code is also sent to the server, which can ask old versions to update (`minAppVersion` in `internal/kindle`).

## Try it without a Kindle account
`test/fakeamazon` is a made-up Amazon with invented books. The test build talks to it, and to a Penqalam on this computer:

```sh
go run ./android/test/fakeamazon 8099          # from the repo root
PORT=8092 KINDLE_IMPORT_USERS='*' go run .      # in another terminal
./android/build.sh test
adb reverse tcp:8092 tcp:8092 && adb reverse tcp:8099 tcp:8099
adb install -r android/out/penqalam-kindle-test.apk
```

Link it with a code from `POST /api/kindle/code`:

```sh
adb shell am start -a android.intent.action.VIEW -d "'penqalamkindle://link?code=CODE'" com.penqalam.kindle
```

`curl 'localhost:8099/control?mode=refuse'` makes the made-up Amazon refuse, `mode=down` fail, and `expire=1` end the session. The rest are listed in its source.
