// Fetching a book's info again, for books added by hand while the catalogs were down. Shared
// by the Library and the book screen, so a cover shows its loader wherever it is on screen.
import { SvelteSet } from 'svelte/reactivity'
import { toast } from 'svelte-sonner'
import { ApiError } from './api'
import { refreshBook, type Book } from './books'

/** Ids of books whose info is being fetched right now. */
export const refreshing = new SvelteSet<number>()

/** Tries to fill in a book's info. Returns the updated book, or null (with a toast) if it failed. */
export async function refreshInfo(book: Book): Promise<Book | null> {
  if (refreshing.has(book.id)) return null
  refreshing.add(book.id)
  try {
    const fresh = await refreshBook(book.id)
    toast.success(`Found the info for "${fresh.title}".`)
    return fresh
  } catch (e) {
    if (e instanceof ApiError && e.code === 'not_found') {
      toast.error("The book catalogs don't have this book. Check its title, or try again later.")
    } else {
      toast.error("Still couldn't fetch book info. Try again later.")
    }
    return null
  } finally {
    refreshing.delete(book.id)
  }
}
