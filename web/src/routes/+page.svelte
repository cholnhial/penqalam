<script lang="ts">
  import Book from '$lib/book/Book.svelte'

  const pageTitle = 'Penqalam: save highlights from printed books with your phone'
  const description =
    'Photograph a page of any printed book and Penqalam reads it, page number and all, so you can highlight without marking the book. Already marked it? It lifts your highlighter marks too, in colour. Scan a barcode to add a book, search your highlights, export them as Markdown or CSV. Bring in your Kindle highlights with the Android app. Free, open source, and works in any browser.'
  const jsonLd = JSON.stringify({
    '@context': 'https://schema.org',
    '@type': 'WebApplication',
    name: 'Penqalam',
    url: 'https://penqalam.com/',
    description,
    applicationCategory: 'LifestyleApplication',
    operatingSystem: 'Any',
    browserRequirements: 'Requires a modern web browser with JavaScript',
    isAccessibleForFree: true,
    offers: { '@type': 'Offer', price: '0', priceCurrency: 'USD' },
    license: 'https://www.gnu.org/licenses/agpl-3.0.html',
    image: 'https://penqalam.com/og.png',
  })
</script>

<svelte:head>
  <title>{pageTitle}</title>
  <meta name="description" content={description} />
  <link rel="canonical" href="https://penqalam.com/" />
  <meta property="og:title" content={pageTitle} />
  <meta property="og:description" content={description} />
  <meta name="twitter:title" content={pageTitle} />
  <meta name="twitter:description" content={description} />
  {@html `<script type="application/ld+json">${jsonLd}</script>`}
</svelte:head>

<Book />
