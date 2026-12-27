<script lang="ts">
  // One question: the reader answers from memory, then sees how they did beside the passage. The
  // passage is always shown, because it is the truth and the AI's comment only help.
  import { onDestroy, onMount, tick } from 'svelte'
  import { toast } from 'svelte-sonner'
  import { Button } from '$lib/components/ui/button'
  import { ApiError, errorMessage } from '$lib/api'
  import { byline } from '$lib/books'
  import { place } from '$lib/highlights'
  import { relogin } from '$lib/relogin'
  import {
    answerQuestion,
    clearDraft,
    loadDraft,
    markQuestion,
    practiseQuestion,
    rejectQuestion,
    retryQuestion,
    saveDraft,
    setDropped,
    type Item,
    type Mark,
  } from '$lib/review'

  let {
    item,
    again,
    onnext,
  }: {
    item: Item
    /** The second try at a question missed today. */
    again: boolean
    onnext: (o: { mark: Mark | null; dropped: boolean }) => void
  } = $props()

  // Practice: marked, but the schedule stays as it is. The final mark goes with Next, so the
  // reader can first correct the AI.
  // svelte-ignore state_referenced_locally (keyed: one component per question)
  const practice = item.counts === false && !again
  // svelte-ignore state_referenced_locally
  const questionId = item.questionId

  const names: Record<Mark, string> = { missed: 'Forgot', partly: 'Partly', got_it: 'Got it' }
  const marks = Object.keys(names) as Mark[]

  // ask: writing. self: the AI can't mark, so the reader does, beside the passage. done: marked.
  // gone: the highlight was deleted, or its book left review. rejected: a bad question.
  let phase = $state<'ask' | 'self' | 'done' | 'gone' | 'rejected'>('ask')
  // svelte-ignore state_referenced_locally (keyed: one component per question)
  const draft = loadDraft(item.questionId)
  let text = $state(draft.text)
  let hinted = $state(draft.hinted)
  let busy = $state<'check' | 'mark' | 'drop' | 'reject' | 'next' | null>(null)
  let problem = $state('') // why it couldn't be marked
  let offerSelf = $state(false)

  let mark = $state<Mark | null>(null)
  let feedback = $state('')
  let byAI = $state(false)
  let changing = $state(false)
  let dropped = $state(false)
  let stopped = $state(false) // rejected once too often: the idea isn't asked about any more

  let field = $state<HTMLTextAreaElement | null>(null)
  let question = $state<HTMLElement | null>(null)
  let result = $state<HTMLElement | null>(null)

  onMount(() => {
    // On a phone the keyboard would hide half the question, so it waits for a tap.
    if (matchMedia('(pointer: fine)').matches) field?.focus()
    else question?.focus({ preventScroll: true })
  })

  async function show(next: typeof phase) {
    phase = next
    await tick()
    result?.focus({ preventScroll: true })
    scrollTo({ top: 0 })
  }

  const keep = () => saveDraft(item.questionId, text, hinted)
  function hint() {
    hinted = true
    keep()
  }

  /** What to do when the server says no. */
  function refused(e: unknown) {
    if (relogin(e)) return
    const code = e instanceof ApiError ? e.code : ''
    problem = errorMessage(e)
    if (code === 'answered') {
      // Marked in another tab, or the reply was lost on its way here.
      clearDraft()
      show('done')
    } else if (code === 'not_found') {
      clearDraft()
      show('gone')
    } else if (code === 'review_limit' || code === 'review_unavailable') {
      show('self')
    } else {
      offerSelf = code === 'review_failed'
    }
  }

  async function check() {
    const answer = text.trim()
    if (busy || !answer) return
    busy = 'check'
    problem = ''
    offerSelf = false
    try {
      const r = again
        ? await retryQuestion(item.questionId, { answer })
        : practice
          ? await practiseQuestion(item.questionId, { answer, hinted })
          : await answerQuestion(item.questionId, answer, hinted)
      ;({ mark, feedback } = r)
      byAI = true
      clearDraft()
      show('done')
    } catch (e) {
      refused(e)
    } finally {
      busy = null
    }
  }

  /** The reader's own mark: the first one, or a change of the one given. */
  async function choose(m: Mark) {
    if (busy) return
    if (m === mark) return void (changing = false)
    busy = 'mark'
    problem = ''
    try {
      if (again) await retryQuestion(item.questionId, { mark: m })
      else if (!practice) await markQuestion(item.questionId, m)
      mark = m
      sent = false
      changing = false
      clearDraft()
      if (phase !== 'done') show('done')
    } catch (e) {
      if (phase !== 'done') refused(e)
      else if (!relogin(e)) toast.error(errorMessage(e))
    } finally {
      busy = null
    }
  }

  let sent = false
  // Leaving instead of tapping Next keeps the mark too: Forgot has said when it comes back.
  function leave() {
    if (!practice || sent || !mark || dropped) return
    sent = true
    practiseQuestion(questionId, { mark }, true).catch(() => {})
  }
  onDestroy(leave)

  async function next() {
    if (busy) return
    if (practice && mark && !dropped) {
      busy = 'next'
      try {
        if (!sent) await practiseQuestion(questionId, { mark })
        sent = true
      } catch (e) {
        const gone = e instanceof ApiError && e.code === 'not_found' // nothing left to save
        if (!gone) {
          if (!relogin(e)) toast.error(errorMessage(e))
          return
        }
        sent = true
      } finally {
        busy = null
      }
    }
    onnext({ mark, dropped })
  }

  async function reject() {
    if (busy) return
    busy = 'reject'
    try {
      ;({ stopped } = await rejectQuestion(questionId))
      mark = null // it doesn't count, so there's nothing to save or try again
      clearDraft()
      show('rejected')
    } catch (e) {
      if (!relogin(e)) toast.error(errorMessage(e))
    } finally {
      busy = null
    }
  }

  async function drop(on: boolean) {
    if (busy) return
    busy = 'drop'
    try {
      await setDropped(item.ideaId, on)
      dropped = on
    } catch (e) {
      if (!relogin(e)) toast.error(errorMessage(e))
    } finally {
      busy = null
    }
  }
</script>

<svelte:window onpagehide={leave} />

{#snippet choices()}
  <div class="flex flex-wrap gap-2" role="group" aria-label="How well did you remember it?">
    {#each marks as m (m)}
      <Button variant="outline" class="h-11 px-4 aria-pressed:border-primary aria-pressed:text-primary" aria-pressed={mark === m} disabled={!!busy} onclick={() => choose(m)}>
        {names[m]}
      </Button>
    {/each}
  </div>
{/snippet}

<p class="text-sm text-muted-foreground">
  {item.book.title}{item.book.authors.length ? ` · ${byline(item.book.authors)}` : ''}
</p>
<h2
  bind:this={question}
  tabindex="-1"
  class={['mt-2 font-serif text-balance outline-none', phase === 'ask' ? 'text-2xl leading-snug font-medium' : 'text-lg leading-snug text-muted-foreground']}
>
  {item.question}
</h2>
{#if practice && phase === 'ask'}
  <p class="mt-2 text-sm text-muted-foreground" data-testid="practice">
    {item.returns ? 'Practice. Your schedule only changes if you forget it.' : 'Practice. It doesn’t change your schedule.'}
  </p>
{/if}

{#if phase === 'ask'}
  <form
    class="mt-5 grid gap-3"
    onsubmit={(e) => {
      e.preventDefault()
      check()
    }}
  >
    {#if hinted && item.hint}
      <div class="rounded-lg border bg-muted p-4" data-testid="hint">
        <p class="text-xs font-semibold tracking-wide text-muted-foreground uppercase">The passage, with its key words hidden</p>
        <p class="mt-2 font-serif text-lg leading-snug whitespace-pre-line">{item.hint}</p>
      </div>
    {/if}
    <label for="answer" class="sr-only">Your answer</label>
    <textarea
      id="answer"
      bind:this={field}
      bind:value={text}
      oninput={keep}
      rows="4"
      maxlength={2000}
      readonly={busy === 'check'}
      placeholder="Your answer, in your own words"
      class="w-full min-w-0 resize-y rounded-md border border-input bg-card px-3 py-2 text-base shadow-xs outline-none placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50"
      onkeydown={(e) => {
        if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) check()
      }}
    ></textarea>
    {#if problem}
      <div role="alert" class="text-sm">
        <p class="text-destructive">{problem}</p>
        {#if offerSelf}
          <Button type="button" variant="outline" class="mt-2 h-11 px-4" onclick={() => ((problem = ''), show('self'))}>Mark it myself</Button>
        {/if}
      </div>
    {/if}
    <div class="flex flex-wrap items-center gap-2">
      <Button type="submit" class="h-11 px-5 text-base" disabled={!!busy || !text.trim()}>{busy === 'check' ? 'Checking…' : 'Check'}</Button>
      {#if item.hint && !hinted}
        <Button type="button" variant="outline" class="h-11 px-4 text-base" disabled={!!busy} onclick={hint}>Hint</Button>
      {/if}
      <Button type="button" variant="ghost" class="h-11 px-3 text-base text-muted-foreground" disabled={!!busy} onclick={() => choose('missed')}>
        I don’t remember
      </Button>
    </div>
  </form>
{:else}
  <section bind:this={result} tabindex="-1" class="mt-5 grid gap-5 outline-none" aria-label="How you did">
    {#if phase === 'self'}
      <div>
        <p class="font-serif text-2xl font-medium">How well did you remember it?</p>
        {#if problem}<p class="mt-1 text-muted-foreground">{problem}</p>{/if}
        <div class="mt-3">{@render choices()}</div>
      </div>
    {:else if phase === 'gone'}
      <p>This highlight isn’t in your review any more.</p>
    {:else if phase === 'rejected'}
      <p data-testid="rejected">
        Thanks. That answer doesn’t count, and {stopped ? 'you won’t be asked about this again.' : 'you’ll get a different question another day.'}
      </p>
    {:else if mark}
      <div>
        <p class="font-serif text-2xl font-medium" data-testid="mark">{names[mark]}</p>
        {#if feedback}<p class="mt-1 leading-relaxed">{feedback}</p>{/if}
        {#if byAI && hinted && !again && !practice && mark === 'partly'}
          <p class="mt-1 text-sm text-muted-foreground">With a hint, a right answer counts as Partly, so the idea comes back sooner.</p>
        {/if}
        {#if mark === 'missed' && !again && !dropped && (!practice || item.returns)}
          <p class="mt-1 text-sm text-muted-foreground">{practice ? 'You’ll be asked again tomorrow.' : 'You’ll get one more try at the end.'}</p>
        {/if}
      </div>
    {:else}
      <p>{problem}</p>
    {/if}

    {#if phase !== 'gone' && phase !== 'rejected'}
      {#if text.trim()}
        <div>
          <p class="text-xs font-semibold tracking-wide text-muted-foreground uppercase">Your answer</p>
          <p class="mt-1 whitespace-pre-line">{text.trim()}</p>
        </div>
      {/if}
      <figure class="rounded-lg border border-l-4 border-l-hl-yellow bg-card px-4 py-3" data-testid="passage">
        <blockquote class="font-serif text-lg leading-snug whitespace-pre-line">{item.passage}</blockquote>
        {#if item.note}<p class="mt-2 text-sm whitespace-pre-line text-muted-foreground">{item.note}</p>{/if}
        {#if item.pageNumber}
          <figcaption class="mt-2 text-sm text-muted-foreground">{place({ pageNumber: item.pageNumber, location: 0 })}</figcaption>
        {/if}
      </figure>
      {#if item.points.length}
        <div data-testid="points">
          <p class="text-xs font-semibold tracking-wide text-muted-foreground uppercase">A good answer has</p>
          <ul class="mt-1 list-disc pl-5 leading-relaxed">
            {#each item.points as p, i (i)}<li>{p}</li>{/each}
          </ul>
        </div>
      {/if}
    {/if}

    {#if phase !== 'self'}
      <div class="grid gap-3">
        <div class="flex flex-wrap items-center gap-2">
          <Button class="h-11 px-6 text-base" disabled={!!busy} onclick={next}>Next</Button>
          {#if mark && !again}
            <Button variant="ghost" class="h-11 px-3 text-muted-foreground" aria-expanded={changing} onclick={() => (changing = !changing)}>
              {byAI ? 'Marked wrong?' : 'Change mark'}
            </Button>
          {/if}
          {#if phase === 'done' && mark && !dropped}
            <Button variant="ghost" class="h-11 px-3 text-muted-foreground" disabled={!!busy} onclick={reject}>Bad question</Button>
          {/if}
        </div>
        {#if changing && phase === 'done'}{@render choices()}{/if}
        {#if phase === 'done'}
          {#if dropped}
            <p class="text-sm text-muted-foreground" role="status">
              You won’t be asked about this again.
              <button type="button" class="min-h-10 px-2 font-medium text-primary underline-offset-4 hover:underline" disabled={!!busy} onclick={() => drop(false)}>Undo</button>
            </p>
          {:else}
            <Button variant="ghost" class="-ml-3 h-10 justify-self-start px-3 text-sm text-muted-foreground" disabled={!!busy} onclick={() => drop(true)}>
              Stop asking about this
            </Button>
          {/if}
        {/if}
      </div>
    {/if}
  </section>
{/if}
