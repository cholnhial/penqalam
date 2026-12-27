// What the bottom bar's big camera button does while a book is open in Capture: take a photo.
// Capture sets it and clears it on leaving; without it the button is a link to Capture.
export type ShutterAction = {
  /** What the photo will be, shown under the button: "New photo", "Next page"… */
  label: string
  /** Opens the camera. Call it within the tap, or the browser won't. */
  take: () => void
}

export const shutter = $state<{ action: ShutterAction | null }>({ action: null })
