import { createEffect, createMemo, createResource, createSignal, For, on, Show } from 'solid-js'
import type { Line, Report as Doc } from '../lib/types'
import { plural, span, stamp, utcDay } from '../lib/fmt'
import { chooseEvent, desk, events, get, refreshReports, reportDays } from '../state'
import { Badge, Key } from '../ui/bits'

/** The day in prose. Every sentence carries the numbered facts it rests on. */
export function Report() {
  const [day, setDay] = createSignal<string | null>(null)
  const [asked, setAsked] = createSignal(false)
  const shown = () => day() ?? reportDays()[0]
  const [doc, { refetch }] = createResource(() => shown(), (d) => get<Doc>(`/api/report?day=${d}`))
  createEffect(on(() => [reportDays(), desk()?.busy], () => { setAsked(false); void refetch() }, { defer: true }))
  const facts = createMemo(() => new Map((doc.latest?.facts ?? []).map((f) => [f.id, f])))
  const [open, setOpen] = createSignal<string | null>(null)
  const show = (id: string) => {
    setOpen(id)
    const f = facts().get(id)
    if (f?.event && events.has(f.event)) chooseEvent(f.event)
    queueMicrotask(() => document.getElementById(`fact-${id}`)?.scrollIntoView({ block: 'nearest' }))
  }
  const write = async () => {
    setAsked(true)
    const r = await fetch('/api/report', { method: 'POST', headers: { 'X-GIOS': '1' } }).catch(() => null)
    if (!r?.ok) setAsked(false)
    void refreshReports()
  }
  const lines = (d: Doc) => [...d.summary, ...d.sections.filter((s) => s.id !== 'links' && s.id !== 'gaps').flatMap((s) => s.lines)]
  const date = (d: string) => new Date(d + 'T00:00Z').toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' })
  const Text = (p: { l: Line }) => <>{p.l.text} <For each={p.l.cites}>{(c) => <button class="cite" aria-label={`Fact ${c}`} title={facts().get(c)?.text} onClick={() => show(c)}>{c}</button>}</For> </>
  return (
    <>
      <div class="head">
        <h2>Situation report</h2><span class="fill" />
        <Show when={desk()?.busy} fallback={<Key disabled={asked()} onPress={() => void write()}>{asked() ? 'Asking' : 'Write a new one now'}</Key>}><span class="calc cut">{desk()!.phase || 'Writing'}</span></Show>
      </div>
      <div class="head" style={{ height: '30px', 'overflow-x': 'auto' }}>
        <For each={reportDays().slice(0, 14)}>{(d) => <Key on={shown() === d} onPress={() => setDay(d)}>{utcDay(Date.parse(d + 'T00:00Z') / 1000)}</Key>}</For>
      </div>
      <div class="scroll">
        <Show when={doc.latest} fallback={<p class="empty">{desk()?.busy ? 'The first report is being written.' : 'The first report is written a few minutes after GIOS starts.'}</p>}>{(d) => (
          <article class="page prose">
            <header>
              <h3 style={{ 'font-size': '19px', 'line-height': 1.25 }}>{date(d().day)}</h3>
              <p class="dim" style={{ 'font-size': '12px' }}>
                {d().final ? 'The whole day' : `The 24 hours to ${stamp(d().at)}`}. {d().writer === 'local-ai' ? `Written on this computer by the AI model ${d().model} in ${span(d().seconds)}. Of ${plural(lines(d()).length, 'sentence')}, ${lines(d()).filter((l) => l.ai).length} are its own and passed every check. The rest are the facts, word for word.` : 'Written by fixed rules.'}
              </p>
            </header>
            <section>
              <div style={{ display: 'flex', gap: '8px', 'align-items': 'center' }}><h3>In short</h3><Badge level={d().level} /></div>
              <p style={{ 'font-size': '14px' }}><For each={d().summary}>{(l) => <Text l={l} />}</For></p>
            </section>
            <For each={d().sections}>{(s) => (
              <Show when={s.lines.length}><section>
                <h3>{s.title}</h3>
                <Show when={s.writer === 'local-ai'} fallback={<ul style={{ 'margin-top': '4px' }}><For each={s.lines}>{(l) => <li style={{ 'margin-top': '3px' }}><Text l={l} /></li>}</For></ul>}><p><For each={s.lines}>{(l) => <Text l={l} />}</For></p></Show>
              </section></Show>
            )}</For>
            <section>
              <h3>Facts used</h3>
              <p class="note">Sentences may only use these. Each comes straight from a source or from a calculation on this computer.</p>
              <ol style={{ 'margin-top': '6px', 'font-size': '12px' }}><For each={d().facts}>{(f) => (
                <li id={`fact-${f.id}`} style={{ display: 'grid', 'grid-template-columns': '34px 1fr', gap: '6px', padding: '3px 4px', background: open() === f.id ? '#0f2830' : undefined }}>
                  <button class="cite" style={{ 'text-align': 'left' }} onClick={() => show(f.id)}>{f.id}</button><span><span class={`l${Math.max(1, f.level)}`}>{f.text}</span> <span class="dim">{f.srcs?.join(', ')}</span></span>
                </li>
              )}</For></ol>
            </section>
            <Show when={d().dropped?.length}>
              <section>
                <h3>Sentences the checks refused, {d().dropped.length}</h3>
                <p class="note">The AI wrote these, but they add to the facts or could be read as doing so. The facts appear in their own words instead.</p>
                <ul style={{ 'margin-top': '6px', 'font-size': '12px' }}><For each={d().dropped}>{(x) => <li style={{ 'margin-top': '5px' }}><s class="dim">{x.text}</s> <span class="l2">{x.why}</span></li>}</For></ul>
              </section>
            </Show>
            <Show when={!desk()?.ai}><p class="note">No AI model is installed, so reports are written by fixed rules. Run scripts/get-model.ps1 to add one. It runs only on this computer.</p></Show>
            <Show when={desk()?.err}><p class="l2">{desk()!.err![0].toUpperCase() + desk()!.err!.slice(1)}.</p></Show>
          </article>
        )}</Show>
      </div>
    </>
  )
}
