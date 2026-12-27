# The bottom bar's capture button takes the photo

## Context

On phones, once a page is open in Capture, the only always-available way to photograph another is "New photo" in the header. After reading and highlighting to the foot of a page, the reader must scroll all the way up. Meanwhile the big camera button in the bottom bar is always in reach, but on this screen it only links to the page they're already on.

Outcome: in a capture session, the big button opens the camera, and says what the photo will be.

## Behaviour (phone)

| Where the reader is | Big button | Caption under it |
|---|---|---|
| Any other screen | Goes to Capture (as now), back to the open page if there is one | none |
| Capture, choosing a book | Link, as now | none |
| Capture, book chosen, no page yet | Opens the camera | Take photo |
| A page is open, being read, or failed to read | Opens the camera | New photo |
| A highlight continues on the next page | Opens the camera | Next page |
| A carried-over highlight is still unfinished | Opens the camera | Retake page |

    Library      ( camera )      Search
                 Next page

- The caption is the addition to the original idea: the same tap can mean new, next or retake, so the button should say which.
- From other screens the first tap still goes to Capture, not to the camera: the reader may be coming back to highlight more.
- Closing the camera without a photo leaves the page open.
- **Unsaved highlights are protected.** A new photo replaces the page, and any highlight marked "Not saved" goes with it. So if one failed to save, the tap retries it and shows "1 highlight isn't saved yet" with a "Take photo anyway" action, instead of opening the camera. A highlight that continues on the next page is exempt: its text is carried along, saved or not.
- The header's "New photo" stays, on phones too: readers already know it, and the big button has so far only meant "go to Capture". Remove it later if it goes unused.
- "Choose a photo" and the "Next page" strip stay as they are.

## Approaches considered

1. **Reuse the big button, with a caption (recommended).** Always in thumb reach, adds nothing to the screen.
2. Make the header sticky. Takes reading space, and is out of thumb reach.
3. Add a "Next page" button at the foot of the page. Only helps at the very bottom, and competes with the big button.

## Changes

1. **New `web/src/lib/capture/shutter.svelte.ts`**: shared state, `shutter.action: { label: string; take: () => void } | null`, following the `$state` module pattern of `current.svelte.ts`.
2. **`web/src/routes/(app)/capture/+page.svelte`**
   - One derived label from the existing `open?.carry` / `open?.continues` logic, plus "Take photo" when there is no page, reading or error. The header button uses the same label.
   - An `$effect` sets `shutter.action` while `bookId` is set, with `take` a new `takePhoto()`, and clears it on cleanup, so leaving the screen restores the link.
   - `takePhoto()`: if any `open.passages` has state `error` (other than the one that `continues`), call the existing `save()` on each and show the toast, whose action calls `cameraInput?.click()`; otherwise click the input at once. The header button and the "Next page" strip's camera button use it too.
3. **`web/src/lib/components/AppShell.svelte`** (phone bar only)
   - With `shutter.action`, render a `<button>` in place of the link, same look, calling `take()` directly in the click handler: browsers only open the camera from within a tap.
   - Show the caption in the bar's existing small label style, and offset the button so the bar's height doesn't jump. The caption is part of the button's accessible name.
   - Update the header comment.

No server changes. `PageSearch` sits 6.25rem up, clear of the bar; confirm on screen.

## Verification

- `npm run check`, `npm test` and `npm run build` in `web/`.
- In the running app at phone width: walk each row of the table with a photo, scrolled to the foot of a long page. Check that the tap opens the file chooser, cancelling keeps the page, and leaving Capture restores the link.
- Check that a photo taken through the big button on "Next page" joins the highlight across both pages.
- Go offline, make a highlight, tap the big button: the camera stays closed, the toast shows, and "Take photo anyway" works.
- Check that the caption doesn't collide with the search button, in light and dark, and that desktop is unchanged.
- On a real phone after deploy: the camera itself opens.

