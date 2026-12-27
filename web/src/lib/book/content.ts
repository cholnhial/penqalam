// The words of the Penqalam book (the landing page). Each unit is one spread on a wide screen
// and one page (two for Privacy and Terms) on a phone. Copy follows brand.md: calm, short, no
// exclamation marks.
import captureHighlight from './shots/capture-highlight.webp'
import scanCard from './shots/scan-card.webp'
import captureRead from './shots/capture-read.webp'
import captureLift from './shots/capture-lift.webp'
import reviewMarked from './shots/review-marked.webp'
import pageSearch from './shots/page-search.webp'
import settingsReader from './shots/settings-reader.webp'

export type Tint = 'pen' | 'qalam' | 'yellow'
export type IconName = 'phone' | 'ereader' | 'tablet' | 'laptop' | 'house' | 'server' | 'file-md' | 'file-csv' | 'box' | 'shield' | 'scales'

export type Art =
  | { kind: 'shot'; src: string; alt: string; tint: Tint }
  | { kind: 'icons'; icons: IconName[]; alt: string; tint: Tint }

export type Section = { heading: string; text: string[] }

export type Unit =
  | { id: 'cover'; label: string; kind: 'cover' }
  | { id: string; label: string; kind: 'feature'; title: string; body: string[]; art: Art; link?: { href: string; text: string } }
  | { id: string; label: string; kind: 'legal'; title: string; icon: IconName; updated: string; columns: [Section[], Section[]] }
  | { id: 'start'; label: string; kind: 'end' }

export const repo = 'https://github.com/cholnhial/penqalam'
export const contact = 'hello@penqalam.com'

export const title = 'Highlights from paper books'
export const lede =
  'Photograph a page and pick the lines worth keeping. Penqalam saves them with the page number, and your book stays clean.'

export const units: Unit[] = [
  { id: 'cover', label: 'Cover', kind: 'cover' },
  {
    id: 'clean-books',
    label: 'Keep your books clean',
    kind: 'feature',
    title: 'Leave the highlighter on the desk',
    body: [
      'Photograph the page you’re reading, then choose the lines worth keeping. Long-press a word, drag the marks to the end of the passage, and it’s saved.',
      'The book stays as clean as the day you bought it, and the highlight sits where you’ll find it again, not in a margin you’ll never reopen.',
    ],
    art: { kind: 'shot', src: captureHighlight, alt: 'A photographed page in Penqalam, with a sentence highlighted in yellow between two drag marks and a Highlight button above it', tint: 'yellow' },
  },
  {
    id: 'add-a-book',
    label: 'Add a book',
    kind: 'feature',
    title: 'Scan the barcode, add the book',
    body: [
      'Point your camera at the barcode on the back cover and Penqalam finds the edition: its cover, author, publisher and page count.',
      'An old book with no barcode? Search by title and pick the right edition from the covers.',
    ],
    art: { kind: 'shot', src: scanCard, alt: 'Penqalam after scanning a book’s barcode, showing the book’s cover, title and author with an Add to library button', tint: 'pen' },
  },
  {
    id: 'reads-the-page',
    label: 'Reads the whole page',
    kind: 'feature',
    title: 'Every line, and the page number',
    body: [
      'Penqalam reads the whole page: italics, quotations, footnote markers, the running head and the number printed in the corner.',
      'Each highlight is saved with its page, and the book you’re reading stays selected, so the next page is one photo away.',
    ],
    art: { kind: 'shot', src: captureRead, alt: 'The top of a captured page in Penqalam: the book’s title, the note that the page was read in a few seconds, and the page number 135', tint: 'qalam' },
  },
  {
    id: 'lift-highlights',
    label: 'Lift your highlights',
    kind: 'feature',
    title: 'Already used a highlighter?',
    body: [
      'Some of your books were marked long before Penqalam. Turn on Lift highlights, photograph the page, and every marked passage is saved in its own colour, with its page number.',
      'One that runs over the page? Photograph the next, and Penqalam joins the two into one.',
    ],
    art: { kind: 'shot', src: captureLift, alt: 'A captured page in Penqalam with three passages lifted from the paper, highlighted in green, yellow and pink', tint: 'yellow' },
  },
  {
    id: 'remember',
    label: 'Remember what you read',
    kind: 'feature',
    title: 'Remember what you read',
    body: [
      'A few questions a day about the lines you kept. Answer in your own words, and Penqalam shows what you had, what you missed and the passage itself.',
      'Each idea comes back as it starts to fade. You choose the books, and nothing goes to the AI until you do.',
    ],
    art: { kind: 'shot', src: reviewMarked, alt: 'An answer marked in Penqalam: Partly, with what was missing, the reader’s own answer, and the highlighted passage from Walden', tint: 'qalam' },
  },
  {
    id: 'search-the-page',
    label: 'Search the page',
    kind: 'feature',
    title: 'Find the line, back to the book',
    body: [
      'Remember a phrase? Search the page and Penqalam jumps to it and selects it, ready to highlight.',
      'A few seconds, and you’re reading again.',
    ],
    art: { kind: 'shot', src: pageSearch, alt: 'Searching a captured page in Penqalam: the match is selected on the page and the search bar reads 1 of 1', tint: 'pen' },
  },
  {
    id: 'your-reader',
    label: 'Choose your reader',
    kind: 'feature',
    title: 'Choose who reads your pages',
    body: [
      'Penqalam reads your pages for free: Claude Haiku reads each one in seconds, up to 30 a day, on credit we keep topped up, through providers that don’t keep or train on your pages.',
      'Want more, or another model? Add your own OpenRouter key. Or let your phone read the page itself: private, but much less accurate, and it can’t lift highlighter marks.',
    ],
    art: { kind: 'shot', src: settingsReader, alt: 'Penqalam’s settings for reading pages: the free reader, recommended, with 30 pages a day; on your phone; and your own OpenRouter key, optional', tint: 'yellow' },
  },
  {
    id: 'anywhere',
    label: 'Use it anywhere',
    kind: 'feature',
    title: 'Wherever there’s a browser',
    body: [
      'iPhone or Android, a tablet or a laptop: Penqalam runs in the browser, so there’s nothing to install and nothing to update.',
      'Add it to your home screen and it opens like an app, with your library on every device you sign in on.',
    ],
    art: { kind: 'icons', icons: ['phone', 'tablet', 'laptop'], alt: 'A phone, a tablet and a laptop, drawn in ink', tint: 'qalam' },
  },
  {
    id: 'kindle',
    label: 'Kindle highlights',
    kind: 'feature',
    title: 'Bring your Kindle highlights too',
    body: [
      'Read on a Kindle as well? Our small companion app for Android brings in your Kindle books, highlights and notes, so paper and screen share one library.',
      'You sign in on Amazon’s own page, on your phone, and we never see your password. It’s Android only for now: create an account, then get the app from Settings.',
    ],
    art: { kind: 'icons', icons: ['ereader', 'phone'], alt: 'An e-reader and a phone, drawn in ink', tint: 'yellow' },
  },
  {
    id: 'free-or-yours',
    label: 'Free, or host it yourself',
    kind: 'feature',
    title: 'Free here, or yours to run',
    body: [
      'Penqalam is free on penqalam.com. No ads, no trackers, no premium tier.',
      'It’s also open source under the AGPL-3.0 licence: one small Go program and a database file. Run it on your own server and your highlights stay there, unless you use Review, which sends them to the AI that asks about them.',
    ],
    link: { href: repo, text: 'Read the code on GitHub' },
    art: { kind: 'icons', icons: ['house', 'server'], alt: 'A house and a small server, drawn in ink', tint: 'pen' },
  },
  {
    id: 'your-data',
    label: 'Take your data with you',
    kind: 'feature',
    title: 'Take your highlights with you',
    body: [
      'Export one book or your whole library: Markdown for your notes app, CSV for a spreadsheet. Every highlight comes with its note and its page.',
      'And while they’re here, search finds any line across every book you’ve read.',
    ],
    art: { kind: 'icons', icons: ['file-md', 'box', 'file-csv'], alt: 'A Markdown file and a CSV file leaving a box, drawn in ink', tint: 'yellow' },
  },
  {
    id: 'privacy',
    label: 'Privacy',
    kind: 'legal',
    title: 'How your data is used',
    icon: 'shield',
    updated: 'Last updated 26 December 2026',
    columns: [
      [
        {
          heading: 'What we keep',
          text: [
            'Your email address and a one-way hash of your password (argon2id). The books you add, your highlights, notes and page numbers, how you’ve chosen to read pages, and counts of what you’ve used of the free AI today.',
            'If you use Review: the books you chose, the ideas and questions made from your highlights, how well you remembered each one and when, when you last practised it, and your time zone. Also whether you’ve answered our offer of reminders and, if you ask for them, the hour you chose, when the last one was sent and how many have gone since your last review.',
            'If you add an OpenRouter key, it’s stored encrypted, and only its last four characters are ever shown.',
          ],
        },
        {
          heading: 'What we don’t',
          text: [
            'Photos of your pages, or the text read from them: they’re read, never stored. The answers you write in Review: they’re marked, never stored. There are no analytics, ads or trackers, and the only cookie is the one that keeps you signed in.',
          ],
        },
      ],
      [
        {
          heading: 'Who else is involved',
          text: [
            'Unless you choose your phone, each page you photograph goes through penqalam.com to OpenRouter and the model’s provider to be read, on our free credit or your own key. Only providers that don’t keep or train on pages are used, and we don’t store or log the page.',
            'Review is off until you choose books for it. Then the highlights and notes in those books, with their titles and authors, and the answers you write, go the same way, so the AI can write the questions and mark your answers.',
            'Book searches go to Open Library and Google Books through our server, with only the title or ISBN. Mailjet sends our emails; a review reminder, if you ask for them, has one question and its book’s title and author in it. Linode (Akamai) hosts the server. For Kindle imports you sign in to Amazon on your phone; we never get your password or session.',
          ],
        },
        {
          heading: 'Your control',
          text: [
            'Export everything at any time. Delete a highlight, a book or your whole account in Settings: an account is erased at once, and nightly backups age out within 14 days.',
            `Penqalam is run by Chol Nhial Chol. Questions about your data: ${contact}.`,
          ],
        },
      ],
    ],
  },
  {
    id: 'terms',
    label: 'Terms',
    kind: 'legal',
    title: 'Fair use, so it stays free',
    icon: 'scales',
    updated: 'Last updated 24 December 2026',
    columns: [
      [
        {
          heading: 'The deal',
          text: [
            'Penqalam is free, and we’d like it to stay that way for everyone. Use it for your own reading, fairly, so you don’t take away anyone else’s chance to use it. You must be 16 or older.',
          ],
        },
        {
          heading: 'What’s yours',
          text: [
            'Your highlights and notes are yours. The words you highlight belong to their authors: keep them for your own reading and study, not for copying books.',
            'The free reader is best effort: up to 30 pages a day, and it may pause or change. Pages read with your own key are billed to it by OpenRouter.',
          ],
        },
      ],
      [
        {
          heading: 'When we may step in',
          text: [
            'We may suspend or close an account we believe is used unfairly: automated or bulk use, overloading the service, attacking it, storing unlawful content or reproducing books. Where we can, we’ll tell you first.',
          ],
        },
        {
          heading: 'Changes, and no warranty',
          text: [
            'We may change Penqalam or one day stop running it. If we do, we’ll give notice and time to export your highlights.',
            'Penqalam is provided as it is, without warranties. We work to keep it running and your data safe, but can’t promise it will never fail.',
            'Kindle is a trademark of Amazon, which has no part in Penqalam. Kindle import depends on Amazon’s site and may stop working if it changes.',
            `Run by Chol Nhial Chol: ${contact}.`,
          ],
        },
      ],
    ],
  },
  { id: 'start', label: 'Create an account', kind: 'end' },
]

/** Units a link can open the book at (/?read=terms, /#privacy). */
export const readable = new Set(units.map((u) => u.id))
