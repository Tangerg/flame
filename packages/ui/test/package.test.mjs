import assert from "node:assert/strict";
import { test } from "node:test";
import { mkdtemp, writeFile, readFile, rm } from "node:fs/promises";
import { execFileSync } from "node:child_process";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import {
  createConsumerLock,
  packConsumerDependency,
} from "../../../tooling/npm-consumer.mjs";

test("packed UI and icons work without the host or a StyleX compiler", async () => {
  const dir = await mkdtemp(path.join(tmpdir(), "flame-ui-consumer-"));
  try {
    const icons = await packConsumerDependency(
      fileURLToPath(new URL("../../icons", import.meta.url)),
      dir,
    );
    const ui = await packConsumerDependency(
      fileURLToPath(new URL("../", import.meta.url)),
      dir,
    );
    const consumer = {
      private: true,
      type: "module",
      dependencies: {
        "@flame/ui": ui.resolved,
        "@flame/icons": icons.resolved,
        react: ui.manifest.peerDependencies.react,
        "react-dom": ui.manifest.peerDependencies["react-dom"],
      },
    };
    const rootLock = JSON.parse(
      await readFile(new URL("../../../package-lock.json", import.meta.url)),
    );
    await writeFile(path.join(dir, "package.json"), JSON.stringify(consumer));
    await writeFile(
      path.join(dir, "package-lock.json"),
      JSON.stringify(createConsumerLock(rootLock, consumer, [icons, ui])),
    );
    execFileSync(
      "npm",
      ["install", "--offline", "--ignore-scripts", "--no-audit", "--no-fund"],
      { cwd: dir, stdio: "pipe" },
    );
    for (const name of ["@flame/web", "@stylexjs/babel-plugin"]) {
      await assert.rejects(
        readFile(path.join(dir, "node_modules", name, "package.json")),
        { code: "ENOENT" },
      );
    }
    await writeFile(
      path.join(dir, "consumer.mjs"),
      `import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { ActivityFold, ActivityLine, ActivityLink, ActivityText, AsyncContent, Button, CapacityButton, Checkbox, ChoiceList, ChoiceMenu, CommentForm, CommentList, CommentThread, CommitField, ContentDialog, ContentVisibility, DaySections, EventHistory, RecordTime, Diagram, DiffFileList, DiffStat, EditList, EvidenceImage, Facts, FieldList, FileChanges, FileEdit, FileMatches, FilePath, FileResult, FindBar, Flow, FontScaleProvider, Glance, GlanceRow, GlanceSection, Icon, ImageGrid, ImageViewport, InlineDiff, InlineLiteral, JumpRail, LatestButton, LiteralBlock, LiteralChange, MarkdownLabelsProvider, MessageField, MetricTrend, ArrivingText, NavGroup, NavRow, ViewLauncher, ViewMenu, ModeMenu, ToolButton, Notice, NoticeTray, DraftActions, DraftBox, Tabs, ViewTabs, UpdateFeed, StatusDot, NavList, FolderName, SplitView, FolderField, SecretField, ContextBar, FigureViewer, CellGrid, useCellGrid, cellAddress, cellBounds, cellInRange, FrameCanvas, ShortcutKeys, ShortcutList, shortcutLabel, BlockEditor, ColorPalette, AddressBar, RatingBar, RatingEditor, DateTimeField, useDateTimeField, InsertMenu, FileDrop, useFileDrop, FileField, ImportField, ToolStrip, AsyncImage, useAsyncImage, ConfirmButton, CodeField, SavedValueField, PageChecklist, usePageChecklist, EditorSurface, ColorSample, ThemeChoice, SettingSwitch, EditBar, ContentTabs, ReportTable, SwitchMatrix, WeekdayField, formatWeekday, ChoiceField, Readout, CopyMenu, ValueTable, SourceDetails, LimitedTextField, ResourceLink, Link, LiteralField, Input, TextArea, ResultPager, resultPage, TextAttachment, firstLineLabel, textAttachmentLabel, TextIndex, RecordExcerpt, MissingValue, NumberMatrix, useLiveCount, useNumberMatrix, PassageReader, PatchPreview, PatchReader, Playback, Popover, ProgressBar, TransferProgress, QuantityField, RangeField, useRangeField, ReadingBlock, readingViewport, useReadingState, RecordDisclosure, RecordEntry, DecisionBar, RequestCard, ReviewBody, ReviewNoteEditor, useReviewView, ScrollFrame, ScrollRegion, SegmentedControl, Select, SentMessage, SettingChoice, SettingGroup, SkeletonForm, SkeletonList, SkeletonText, Slider, Stats, Steps, StepSummary, Switch, TableReader, TextDiff, ToggleButton, ToggleButtonGroup, useContentVisible } from '@flame/ui';
import { Brain, ThumbsUp, ThumbsDown } from '@flame/icons/react';
import { MarkdownDocument } from './node_modules/@flame/ui/dist/advanced/markdown-renderer.js';
import { providerDisplayName } from '@flame/ui/provider-labels';
import { FileTree } from '@flame/ui/file-tree';
import { typeScaleVariables } from '@flame/ui/typography';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
const h = createElement;
assert.equal(providerDisplayName('AZUREOPENAI'), 'Azure OpenAI');
assert.equal(providerDisplayName('openai-compatible'), 'OpenAI-compatible');
assert.equal(providerDisplayName('local-gateway'), 'Local-gateway');
const theme = readFileSync(new URL(import.meta.resolve('@flame/ui/theme.css')), 'utf8');
for (const [name, size] of Object.entries(typeScaleVariables())) {
  assert.ok(theme.includes(name + ': ' + size + ';'), name);
}
function Visibility() { return h('output', null, useContentVisible() ? 'content-visible' : 'content-hidden'); }
const pagerTurns=[];
const pageOptions={page:1,size:3,first:{current:null},locale:'en',onPageChange:page=>pagerTurns.push(page)};
const matchedItems=['A','B','C','D','E','F','G','H'];
const resultSlice=resultPage({...pageOptions,items:limit=>{
  assert.equal(limit,7);
  return matchedItems.slice(0,limit);
}});
assert.deepEqual(resultSlice.items,['D','E','F']);
assert.equal(resultSlice.controls.start.page,1);
assert.equal(resultSlice.controls.start.first,pageOptions.first);
assert.ok(resultSlice.controls.previous && resultSlice.controls.next);
resultSlice.controls.onMove('previous');
resultSlice.controls.onMove('next');
assert.deepEqual(pagerTurns,[0,2]);
const lastResult=resultPage({...pageOptions,page:3,items:matchedItems.slice(0,4)});
assert.equal(lastResult.page,1);
assert.deepEqual(lastResult.items,['D']);
assert.equal(lastResult.controls.range,'4');
assert.equal(lastResult.controls.next,false);
lastResult.controls.onMove('next');
assert.deepEqual(pagerTurns,[0,2]);
const resultControls=props=>renderToStaticMarkup(h(ResultPager,{label:'Notes',labels:{previous:'Earlier',next:'Later'},onMove(){},...props}));
for (const items of [[],['A'],['A','B','C']]) {
 const small=resultPage({...pageOptions,items});
 assert.equal(small.page,0);
 assert.deepEqual(small.items,items);
 assert.equal(resultControls(small.controls),'');
}
assert.throws(()=>resultPage({...pageOptions,size:0,items:[]}),RangeError);
assert.throws(()=>resultPage({...pageOptions,page:-1,items:[]}),RangeError);
const rangedPager=resultControls(resultSlice.controls);
assert.match(rangedPager,/aria-label="Notes".*aria-label="Earlier".*4[^<]*6.*aria-label="Later"/);
const cursorControls=resultControls({previous:true,next:true,loading:'next'});
assert.match(cursorControls,/Earlier.*Later/);
assert.equal(cursorControls.match(/aria-disabled="true"/g)?.length,2);

const noteIndex = items => renderToStaticMarkup(h(TextIndex,{
  items, locale:'en',labels:{
    search:'Find notes',clear:'Clear notes',empty:'No notes',pages:'Note pages',
    previous:'Earlier entries',next:'Later entries'
  }
}));
const noteRows=noteIndex([
  {id:'05:10',text:'First line'},{id:'06:45',text:''},
  ...Array.from({length:23},(_,minute)=>({id:'07:'+(minute+10),text:'Between'})),
  {id:'09:30',text:'Later text'}
]);
assert.match(noteRows,/Find notes/);
assert.match(noteRows,/First line/);
assert.match(noteRows,/06:45/);
assert.match(noteRows,/Later entries/);
assert.doesNotMatch(noteRows,/Later text/);
assert.match(noteIndex([]),/No notes/);
assert.doesNotMatch(noteIndex([{id:'Noon',text:''}]),/aria-expanded|Later entries/);
const noteSample = (text, query) => renderToStaticMarkup(h(RecordExcerpt,{query},text));
const latePhrase = noteSample('The tide had turned ten minutes earlier. [A+B]  right here','[a+b] right');
assert.match(latePhrase,/sr-only/);
assert.match(latePhrase,/The tide/);
assert(latePhrase.includes('>[A+B] right</mark>'));
assert(noteSample('Family 👩🏽‍💻 time','💻').includes('>👩🏽‍💻</mark>'));
assert.doesNotMatch(noteSample('abc','a.c'),/<mark/);
assert.doesNotMatch(noteSample('abc',' '),/<mark/);
const blockLabels = {
  title:'Edit text', hint:'Press Down Arrow to preview or Enter to edit.',
  save:'Save', cancel:'Cancel', remove:'Remove text', move:'Move to draft',
  lines:n => n + ' lines', characters:n => n + ' chars'
};
const shortLine = 'a'.repeat(63) + '👩🏽‍💻';
assert.equal(firstLineLabel('  \\n ' + shortLine + ' tail\\nhidden',64),shortLine+'…');
assert.equal(firstLineLabel(' \\r\\n  é  \\u2028f',1),'é');
assert.equal(firstLineLabel('\\t ',3),'');
assert.deepEqual(textAttachmentLabel(shortLine,blockLabels),{name:shortLine,size:'64 chars'});
assert.deepEqual(textAttachmentLabel('\\r\\n Note\\r\\nbody',blockLabels),{name:'Note',size:'3 lines'});
const attachmentText = renderToStaticMarkup(h(TextAttachment,{
  labels:blockLabels,text:'Note\\nPrivate body',onSave(){},onMove(){},focusAfterMove(){},onRemove(){}
}));
assert.match(attachmentText,/aria-keyshortcuts="ArrowDown"/);
assert.match(attachmentText,/aria-description="Press Down Arrow to preview or Enter to edit\\."/);
assert.match(attachmentText,/>Note</);
assert.match(attachmentText,/>2 lines</);
assert.doesNotMatch(attachmentText,/Private body/);
const exactLine = renderToStaticMarkup(h(LiteralField, {
 label:'Endpoint',inputMode:'url',id:'endpoint',value:' https://example.test/Aa  ',
 hint:'Type an address',error:'Remove spaces',action:h('button',null,'Reset'),onValueChange(){}
}));
assert.match(exactLine,/Endpoint.*<input/);
assert.match(exactLine,/inputmode="url"/i);
assert.match(exactLine,/<input[^>]*id="[^"]+"/);
assert.match(exactLine,/value=" https:[/][/]example[.]test[/]Aa  "/);
assert.match(exactLine,/aria-invalid="true"/);
assert.match(exactLine,/Remove spaces.*Reset/);
assert.doesNotMatch(exactLine,/Type an address|type="url"/);
for (const control of [exactLine, ...[Input,TextArea].map(field => renderToStaticMarkup(h(field,{literal:true,'aria-label':'Name'})))]) {
  for (const attr of ['autocorrect="off"','autocapitalize="none"','autocomplete="off"','spellcheck="false"','dir="ltr"']) {
    assert.ok(control.toLowerCase().includes(attr),attr);
  }
}
assert.doesNotMatch(renderToStaticMarkup(h(Input,{'aria-label':'Title'})),/autocorrect|spellcheck|autocapitalize|dir="ltr"/i);

const literalDraft = {label:'Source code', value:'a\\n\\tb', rows:'fit', onValueChange() {}};
const snippetInput = renderToStaticMarkup(h(CodeField, {
  ...literalDraft, name:'snippet', hint:'Type here', error:'Fix this token', onSubmit() {}
}));
assert.match(snippetInput, /Source code/);
assert.match(snippetInput, /rows="2"/);
assert.match(snippetInput, /aria-keyshortcuts="Control\\+Enter Meta\\+Enter"/);
assert.match(snippetInput, /spellCheck="false"/i);
assert.match(snippetInput, /aria-invalid="true"/);
assert.match(snippetInput, /Fix this token/);
assert.doesNotMatch(snippetInput, /Type here/);
const sourceOnly = renderToStaticMarkup(h(CodeField, {
  ...literalDraft, value:'x\\n'.repeat(16), label:undefined, 'aria-label':'Source code', readOnly:true, onSubmit() {}
}));
assert.match(sourceOnly, /rows="12"/);
assert.match(sourceOnly, /aria-label="Source code"/);
assert.doesNotMatch(sourceOnly, /aria-keyshortcuts/);
const discard = renderToStaticMarkup(h(ConfirmButton, {
  label: 'Discard draft', target: 2, title: 'Discard changes to Field notes?',
  description: 'Unsaved edits will be lost.', cancelLabel: 'Cancel',
  invalidated: 'The note changed.', onConfirm() { assert.fail(); }
}));
assert.match(discard, /aria-haspopup="dialog".*Discard draft/);
assert.doesNotMatch(discard, /role="alertdialog"|Unsaved edits will be lost/);
const imageLabels = {fit: 'Fit image', actualSize: 'Center at actual size', view: 'View image', close: 'Close image preview', description: 'Image description', zoomIn: 'Zoom in image', zoomOut: 'Zoom out image'};
function PictureRequest() {
  const image = useAsyncImage('source', undefined);
  assert.equal(image.ready, false);
  return h(AsyncImage, {image, alt:'Pier', labels:{...imageLabels,loading:'Reading picture',unavailable:'Image unavailable'}});
}
const waitingImage = renderToStaticMarkup(h(PictureRequest));
assert.match(waitingImage, /role="status".*Reading picture/);
assert.doesNotMatch(waitingImage, /<img|<button/);
const pictures = {label:'Coast', labels:{...imageLabels, preview:name=>'Inspect '+name, previous:'Previous',next:'Next'}};
assert.equal(renderToStaticMarkup(h(ImageGrid, {...pictures, images:[]})), '');
const photos = [{id:'pier', src:'pier.png', alt:'Pier'}, {id:'bay', src:'bay.png', alt:'Bay'}];
const grid = renderToStaticMarkup(h(ImageGrid, {...pictures, images:photos, download:{
  format:'PNG', label:name=>'Save '+name, save:()=>assert.fail(), retryLabel:'Retry', failure:()=>assert.fail()
}}));
assert.match(grid, /aria-label="Coast"/);
assert.match(grid, /Inspect Pier.*Save Pier.*Inspect Bay.*Save Bay/);
assert.equal(grid.match(/aria-haspopup="dialog"/g)?.length, 2);
assert.equal(grid.match(/alt=""/g)?.length, 2);
assert.doesNotMatch(grid, /role="dialog"/);
const capturedPicture = (src)=>renderToStaticMarkup(h(EvidenceImage, {src,alt:'Captured page', labels:imageLabels,unavailable:'No image available'}));
const missingPicture = capturedPicture('');
assert.match(missingPicture,/role="img".*Captured page.*No image available/);
assert.doesNotMatch(missingPicture,/<img |<button /);
console.log(capturedPicture('captured-page.png'));
console.log(renderToStaticMarkup(h(ImageViewport, {image: {src: 'captured-page.png', alt: 'Captured page'}, label: 'Expanded captured page', labels: imageLabels})));
console.log(renderToStaticMarkup(h(MarkdownLabelsProvider, {labels: {callout: {note: '宿主说明'}}}, h(MarkdownDocument, null, '> [!NOTE]\\n> Written with **emphasis**'))));
const capacity = (value, max = 64) => renderToStaticMarkup(h(CapacityButton, {
  label:'Storage used', value, max, locale:'en', formatDetail:(used, total) => used + ' of ' + total + ' GB'
}));
const gauge = capacity(40);
assert.match(gauge, /aria-label="Storage used 63%"/);
assert.match(gauge, /<svg[^>]*aria-hidden="true"/);
assert.doesNotMatch(gauge, /role="img"|role="dialog"/);
assert.match(capacity(-1), /Storage used 0%/);
assert.match(capacity(85), /Storage used 100%/);
assert.equal(capacity(1, 0), '');
assert.equal(capacity(NaN), '');
const transfer = (received) => renderToStaticMarkup(h(TransferProgress, {
  received, total: 2400000, locale: 'en', label: 'File transfer',
  formatAmount: ({ received, total }) => received + ' of ' + total,
  cancel: { label: 'Stop download', onClick() {} },
}));
assert.match(transfer(960000), /aria-valuetext="960 kB of 2.4 MB"/);
const lastByte = transfer(2399999);
assert.match(lastByte, /aria-valuetext="2.3 MB of 2.4 MB"/);
assert.match(lastByte, /aria-valuenow="2399999"/);
assert.match(lastByte, /Stop download/);
assert.doesNotMatch(transfer(2400000), /Stop download/);
console.log(renderToStaticMarkup(h(ProgressBar, {label: 'Review coverage', value: 3, max: 4, locale: 'en'})));
console.log(renderToStaticMarkup(h(Popover, null, h(Popover.Trigger, null, 'Open details'), h(Popover.Content, {'aria-label': 'Portable details'}, 'Captured detail'))));
console.log(renderToStaticMarkup(h(Notice, {status: 'warning', title: 'Reload required', action: {label: 'Reload window', isPending: true, onClick() {}}})));
for (const [variant, count] of [['field', 2], ['dialog', 3]]) {
  const pending = renderToStaticMarkup(h(SkeletonForm, {variant, label: 'Loading form'}));
  assert.equal(pending.match(/role="status"/g)?.length, 1);
  assert.equal(pending.match(/Loading form/g)?.length, 1);
  assert.equal(pending.match(/aria-hidden="true"/g)?.length, count);
  assert.doesNotMatch(pending, /<button|<input|tabindex/i);
}
const unused = [['Hidden', false], ['Absent', null], ['Empty', ''], ['Unset', undefined]];
for (const List of [Facts, Stats]) {
  assert.equal(renderToStaticMarkup(h(List, {values:unused})), '');
  const readings = renderToStaticMarkup(h(List, {
    values:[...unused, ['Bikes', 0], ['Luggage', h(MissingValue, {label:'Not recorded'})]]
  }));
  assert.equal(readings.match(/<dt /g)?.length, 2);
  assert.match(readings, />Bikes<.*<bdi>0<\\/bdi>/);
  assert.match(readings, />Luggage<.*>Not recorded</);
}
const identifier = renderToStaticMarkup(h(InlineLiteral, null, 'logs/  activity'));
assert.match(identifier, /<code dir="ltr"[^>]*>logs\\/  activity</);
assert.doesNotMatch(identifier, /<button/);
const colorValue = renderToStaticMarkup(h(InlineLiteral, {copy:{label:'Copy color', copiedLabel:'Copied'}}, '#678'));
assert.match(colorValue, /aria-label="Copy color"/);
assert.match(colorValue, />#678</);
const literal = renderToStaticMarkup(h(LiteralBlock, {
  label: 'Command', text: 'ls  <path>', copy: {label:'Copy command', copiedLabel:'Copied'}
}));
assert.match(literal, /ls  &lt;path&gt;/);
assert.match(literal, /aria-label="Copy command"/);
const replacement = revised => renderToStaticMarkup(h(LiteralChange, {
  original: ' a  b ', revised,
  labels: {original:'Before',revised:'Replace with',empty:'Empty text'}
}));
assert.match(replacement(''), /Before.* a  b .*Replace with.*Empty text/);
assert.ok(replacement('   ').includes('>   </code>'));
function NewReader() {
  const [reader] = useReadingState();
  return h(LatestButton, {reader, label: 'Back to latest'});
}
const jump = renderToStaticMarkup(h(NewReader));
assert.match(jump, /aria-label="Back to latest"/);
assert.match(jump, / inert=""/);
assert.equal(readingViewport(null), null);
assert.equal(readingViewport({getNativeScrollRef: () => null}), null);
const failure = {title: 'Missing files', staleTitle: 'Earlier files', message: 'Offline', retry: {label: 'Retry read', onClick() {}}};
const filesView = (value, failure) => renderToStaticMarkup(h(AsyncContent,
  {value, failure, loading: h(SkeletonList, {label: 'Reading files'})},
  names => names.length ? names.join(', ') : 'No files'));
assert.match(filesView(undefined), /Reading files/);
const passagePlaceholder = h(SkeletonText, {label: 'Reading a passage'});
assert.match(renderToStaticMarkup(h(AsyncContent, {loading: passagePlaceholder})), /Reading a passage/);
assert.equal(filesView([]), 'No files');
const unavailable = filesView(undefined, failure);
assert.match(unavailable, /Missing files.*Offline.*Retry read/);
assert.doesNotMatch(unavailable, /Reading files|Earlier files|No files/);
const stale = filesView(['notes.md'], failure);
assert.match(stale, /Earlier files.*Retry read.*notes.md/);
assert.doesNotMatch(stale, /Reading files|Missing files/);
for (const path of ['/', '/notes.md', 'design/', 'src//readme.ts', '工作区/図書館/阅读笔记.md']) {
  for (const variant of ['compact', 'wrap', 'code', 'inspect']) {
    const display = renderToStaticMarkup(h(FilePath, {path, variant}));
    assert.equal(display.replace(/<[^>]*>/g, ''), path);
  }
}
const times = [new Date(2026, 4, 6, 19, 5, 37), new Date(2026, 4, 6, 8, 55, 11), new Date(2026, 4, 5, 19, 5, 8)].map(d => d.toISOString());
const history = precision => renderToStaticMarkup(h(DaySections,
  { records: times, at: instant => instant, locale: 'en-GB', precision },
  (instant, time) => h(RecordEntry, { key: instant, recordId: instant, title: 'Reading', time, onOpen() {} })));
const expandable = open => renderToStaticMarkup(h(RecordDisclosure, {
  title: 'River', time: '05:45', defaultOpen: open,
  actions: h('button', {type:'button'}, 'Watch'),
  notice: h('p', null, 'Offline')
}, 'Recorded text'));
const closed = expandable(false);
assert.ok(closed.includes('data-record-disclosure=""'));
assert.match(closed, /aria-expanded="false".*River.*05:45.*<[/]button>.*<[/]h3>.*Watch.*Offline/);
assert.doesNotMatch(closed, /Recorded text/);
assert.match(expandable(true), /aria-expanded="true".*Offline.*Recorded text/);
const minutes = history();
assert.equal(minutes.split('data-slot="record-list"').length - 1, 2);
assert.equal(minutes.split('data-record-id=').length - 1, times.length);
const timeMarkup = (html, at) => html.split('<time dateTime="' + at + '"')[1]?.split('</time>')[0];
assert.match(timeMarkup(minutes, times[0]), /title="[^"]*2026[^"]*19:05:37".*>19:05$/);
assert.ok(minutes.indexOf(times[0]) < minutes.indexOf(times[1]));
assert.match(timeMarkup(history('second'), times[2]), /title="[^"]*19:05:08".*>19:05:08$/);
const recordTime = at => renderToStaticMarkup(h(RecordTime, { at, locale: "en-GB" }));
assert.equal(recordTime('unknown'), '<bdi>unknown</bdi>');
assert.equal(recordTime('2026'), '<bdi>2026</bdi>');
const events = renderToStaticMarkup(h(EventHistory, {
  label: 'Observations', locale: 'en-GB', events: [
    { id: 'seen', at: times[1], title: 'Seen', body: 'Three birds' },
    { id: 'read', at: times[0], title: 'Read', onOpen() {} },
    { id: 'details', at: times[2], title: 'Review', details: h('p', null, 'Hidden review') },
  ],
}));
assert.match(events, /role="list".*aria-label="Observations".*Seen.*Three birds.*<button.*Read.*aria-expanded="false".*Review/);
assert.equal(events.split('role="listitem"').length - 1, 3);
assert.equal(events.split('<button').length - 1, 2);
assert.doesNotMatch(events, /Hidden review/);
const passage = (text, passage) => renderToStaticMarkup(h(PassageReader, {
  label: 'Trip notes', text, passage, nameOf: place => 'Reading ' + place.firstLine, onPassageChange() {},
  actions: { clearLabel: 'Clear mark', items: (_, excerpt) => [
    false, undefined, { label: 'Read ' + excerpt, onClick() {} }
  ] }
}));
const secondLine = { firstLine: 2, lastLine: 2 };
const marked = passage('note\\nA🌊BC', { ...secondLine, firstColumn: 2, lastColumn: 3 });
assert.match(marked, /data-slot="selection-bar".*Reading 2.*Read 🌊B.*Clear mark/);
assert.doesNotMatch(passage('note\\n   ', secondLine), /selection-bar/);
assert.doesNotMatch(passage('single', secondLine), /selection-bar/);
const observations = [0, 6].map((value, i) => ({
  label: ['Morning', 'Afternoon'][i], key: String(i),
  values: [{ value, text: String(value) }]
}));
const trend = (rows, selectedKey) => renderToStaticMarkup(h(MetricTrend, {
  label: 'Daily readings',
  labels: { metrics: 'Totals', plot: 'Sightings', missing: 'Not counted', navigate: 'Use arrows', clear: 'Show day' },
  value: 'boats', onValueChange() {}, selectedKey, onSelectionChange() {},
  plot: {rows, series: [{kind: 'bar', label: 'Boats'}]},
  readout: row => ({
    summary: row?.label ?? 'All day',
    metrics: [
      { value: 'boats', label: 'Boats', figure: row?.values[0].value ?? 6 },
      { value: 'bikes', label: 'Bikes', disabled: true }
    ]
  })
}));
const single = trend(observations.slice(0, 1));
assert.match(single, /All day.*Boats.*Not counted/);
assert.doesNotMatch(single, /role="listbox"|Show day/);
assert.match(trend(observations, '0'), /Morning.*Show day.*Boats.*>0<.*Not counted.*role="listbox"/);
const labels = { unfold: 'View original', fold: 'Show summary' };
const message = renderToStaticMarkup(h(SentMessage, { labels, preview: 'Short note' }, 'Complete note'));
assert.match(message, /data-reading-preview=.*Short note.*aria-hidden="true".*Complete note.*aria-expanded="false".*View original/);
assert.equal(message.split('Complete note').length, 2);
const bubble = editor => renderToStaticMarkup(h(SentMessage.Bubble, {editor}, 'Already sent'));
assert.match(bubble(false), /Already sent/);
assert.doesNotMatch(bubble('Editing'), /Already sent/);
const draft = state => renderToStaticMarkup(h(MessageField, {
  label: 'Message', value: 'Draft', placeholder: 'Write', sendLabel: 'Send',
  onValueChange() {}, onSend() {}, ...state
}));
assert.match(draft({isHeld: true}), /Draft.*disabled/);
assert.doesNotMatch(draft({isHeld: true}), /readOnly/i);
assert.match(draft({isPending: true}), /readOnly=.*Draft/i);
const ask = isFoldable => renderToStaticMarkup(h(RequestCard, {
  question: 'Where did they land?', questionId: 'birds', isFoldable,
  progress: { index: 0, count: 2, labels: { previous: 'Earlier question', current: '1 / 2', next: 'Later question' }, onChange() {} },
  answers: h(DecisionBar.Action, { onClick() {} }, 'Continue')
}, h('input', {'aria-labelledby': 'birds'})));
assert.match(ask(true), /aria-expanded="true".*Where did they land.*Earlier question.*1 \\/ 2.*Later question.*Continue/);
assert.doesNotMatch(ask(), /aria-expanded=/);
const find = state => renderToStaticMarkup(h(FindBar, {
  labels: {find: 'Find', next: 'Next match', close: 'Close'},
  query: 'ferry', onQueryChange() {}, onClose() {}, ...state
}));
const forward = find({status: 'No matches', onMove() {}});
assert.match(forward, /role="search"/);
assert.match(forward, /role="status"[^>]*>No matches/);
assert.equal(forward.match(/<button /g)?.length, 2);
const counted = find({current: 1, total: 2, onMove() {}});
assert.ok(counted.includes('1/2'));
const waiting = find({pending: 'Loading text'});
assert.match(waiting, /aria-label="Loading text"/);
assert.ok(!waiting.includes('1/2'));
assert.match(waiting.match(/<button [^>]*>/)[0], /disabled/);
const editItems = [
  {key: 'room', title: 'Reading room', target: 0, lines: [{label: 'Seats', original: 'Room for 30', revised: 'Room for 40'}]},
  {key: 'cafe', title: 'Cafe', status: 'Removed', lines: []},
  {key: 'hours', title: 'Opening hours', target: 1, lines: [{original:'Saturday',revised:'Sunday'}]}
];
const renderEdits = (props) => renderToStaticMarkup(h(EditList, {
  label: 'Changes', locale: 'en', items: editItems, describe: (a,b) => 'Before ' + a + '. Now ' + b, ...props
}));
const pageEdits = renderEdits({onOpen() {}, page:{size:2, label:n=>'Next ' + n}});
assert.match(pageEdits, /aria-label="Reading room" aria-description="Seats Before Room for 30. Now Room for 40"/);
assert.match(pageEdits, /<del [^>]*>30<.del>.*<ins [^>]*>40<.ins>.*Cafe.*Removed.*Next 1/);
assert.equal(pageEdits.match(/<button /g)?.length,2);
assert.doesNotMatch(pageEdits, /Sunday/);
const chooseEdits = renderEdits({selection: { value:['room'], onValueChange() {} }});
assert.equal(chooseEdits.match(/role="checkbox"/g)?.length,3);
assert.equal(chooseEdits.match(/aria-checked="true"/g)?.length,1);
assert.match(chooseEdits, /aria-description="Before Saturday. Now Sunday"/);
const hours = renderToStaticMarkup(h(InlineDiff, { original:'09:00', revised:'10:00', locale:'en' }));
assert.match(hours, /<del [^>]*>09:00<.del>.*<ins [^>]*>10:00<.ins>/);
const comparisonLabels = {
  changes: 'Changes', original:'Original', revised:'Revised', copyOriginal:'Copy original',
  copyRevised:'Copy revised', copied:'Copied', unchanged:'Unchanged', tooLarge:'Too long',
};
const compareText = (original,revised,language) => renderToStaticMarkup(h(TextDiff,{
  label:'Report',original,revised,language,labels:comparisonLabels
}));
assert.match(compareText('same','same'), /Unchanged/);
assert.match(compareText('Before','After'), /<del [^>]*>Before<.del>.*<ins [^>]*>After<.ins>/);
const compareCode = compareText('const previous = 1;', 'const next = 2;', 'ts');
assert.equal(compareCode.match(/role="region"/g)?.length,1);
assert.match(compareCode, /const next = 2/);
const previewPatch = (files, omitSingleHeading = false) =>
  renderToStaticMarkup(h(PatchPreview, {files, omitSingleHeading}));
assert.equal(previewPatch([]), '');
const move = {path: 'new.ts', previous: {label: 'Renamed from', path: 'old.ts'}};
const moved = previewPatch([move], true);
assert.match(moved, /new.ts.*Renamed from.*old.ts/);
assert.doesNotMatch(moved, /<button |aria-expanded/);
const patchFile = {path: 'speed.ts', patch: 'New calculation', added: 2, removed: 1};
const patchList = previewPatch([move, patchFile], true);
assert.equal(patchList.match(/aria-expanded="true"/g)?.length, 1);
assert.match(patchList, /New calculation/);
assert.doesNotMatch(previewPatch([patchFile], true), /aria-expanded|<button /);
const editPreview = (before, after) => renderToStaticMarkup(h(FileEdit, {
  path: 'time.ts', before, after, labels: {created: 'New file', rewritten: 'Whole replacement'}
}));
assert.doesNotMatch(editPreview('same', 'same'), /aria-expanded|New file|Whole replacement/);
assert.match(editPreview(undefined, 'start'), /New file/);
const rewrite = editPreview('old', 'line\\n'.repeat(1025) + 'last line');
assert.match(rewrite, /Whole replacement/);
assert.match(rewrite, /last line/);
function ReviewPreview({folds}) {
  const view = useReviewView({initial: {folds}});
  const files = [
    {path: 'time.ts', patch: 'Minutes', collapsed: true},
    {path: 'speed.ts', patch: 'Speed'}
  ];
  return h(ReviewBody, {view, files, label: 'Changes'});
}
const previous = new Map([['time.ts', false], ['speed.ts', true]]);
const resumed = renderToStaticMarkup(h(ReviewPreview, {folds: previous}));
assert.match(resumed, /Minutes/);
assert.doesNotMatch(resumed, /Speed/);
const separate = renderToStaticMarkup(h(ReviewPreview));
assert.match(separate, /Speed/);
assert.doesNotMatch(separate, /Minutes/);
const blockProps={
  label:'Notes',description:'Move with arrows',emptyLabel:'Empty paragraph',
  editLabel:'Paragraph',editDescription:'Enter to commit',onSelectionChange(){},
  blocks:[
    {key:'0',paragraph:{text:'Hello',heading:'title',align:'center',formatted:h('strong',null,'Hello'),onCommit(){}},actions:'Change style'},
    {key:0,change:{kind:'deleted',label:'Deleted'},paragraph:{text:'Past',onCommit(){}},actions:'Bring back'},
    {key:'new',change:{kind:'new',label:'New'},paragraph:{text:'',onCommit(){}}},
    {key:'chart',content:h('span',null,'Chart preview')},
  ],
};
const blockMarkup=(selection,readOnly=false)=>renderToStaticMarkup(h(BlockEditor,{...blockProps,selection,readOnly}));
const paragraphs=blockMarkup({key:'0'});
assert.equal(paragraphs.match(/role="listitem"/g)?.length,4);
assert.equal(paragraphs.match(/aria-pressed="true"/g)?.length,1);
assert.ok(paragraphs.includes('<strong>Hello</strong>') && paragraphs.includes('Change style') && !paragraphs.includes('Bring back'));
assert.ok(paragraphs.includes('Empty paragraph') && paragraphs.includes('Chart preview'));
const deletedParagraph=blockMarkup({key:0,editing:true});
assert.ok(deletedParagraph.includes('Bring back') && deletedParagraph.includes('aria-description="Deleted"'));
assert.ok(!deletedParagraph.includes('<textarea'));
const editingParagraph=blockMarkup({key:'0',editing:true});
assert.ok(editingParagraph.includes('<textarea') && editingParagraph.includes('aria-label="Paragraph"'));
assert.ok(editingParagraph.includes('>Hello</textarea>') && editingParagraph.includes('aria-description="Enter to commit"'));
assert.ok(!blockMarkup({key:'0',editing:true},true).includes('<textarea'));
const keys = renderToStaticMarkup(h(ShortcutKeys,{combo:'Shift+J'}));
assert.equal(keys.match(/data-slot="kbd"/g)?.length,2);
assert.ok(keys.includes('Shift+J') && keys.includes('aria-hidden="true"'));
const compactKeys = renderToStaticMarkup(h(ShortcutKeys,{combo:'Shift+J',compact:true}));
assert.equal(compactKeys.match(/data-slot="kbd"/g)?.length,1);
assert.ok(compactKeys.includes(shortcutLabel('Shift+J')));
const shortcuts = renderToStaticMarkup(h(ShortcutList,{
  label:'Keyboard shortcuts',search:{label:'Filter shortcuts',clearLabel:'Clear search'},
  groups:[{label:'Reading',items:[
    {id:'save',label:'Save',combos:['Shift+Enter','Alt+Enter']},
    {id:'map',label:'Map',editable:true,combo:'Shift+J',overridden:true},
    {id:'photo',label:'Photos',editable:true},
  ]}],
  labels:{edit:label=>'Edit '+label,reset:'Reset one',resetAll:'Reset all',or:'or',recording:'Recording',cancel:'Cancel',replace:'Replace',recordAgain:'Retry',empty:'No matches'},
  onEdit(){},onResetAll(){},
}));
assert.ok(shortcuts.includes('Filter shortcuts') && shortcuts.includes('Reset all'));
assert.ok(shortcuts.includes('Edit Map') && shortcuts.includes('Edit Photos') && !shortcuts.includes('Edit Save'));
assert.equal(shortcuts.match(/Reset one/g)?.length,1);
assert.equal(shortcuts.match(/data-slot="kbd"/g)?.length,6);
const canvasProps = {
  width: 800, height: 400, label: 'Layout', selectedKey: 'photo', onSelectionChange(){},
  items: [
    {key:'photo',label:'Pier',accessibleName:'Photo of pier',rotation:-15,frame:{x:80,y:60,width:200,height:180}},
    {key:'title',label:'Morning',fill:'plain',frame:{x:40,y:20,width:300,height:40}},
    {key:'notes',label:'Not positioned'},
  ],
};
const layoutPreview = renderToStaticMarkup(h(FrameCanvas,canvasProps));
assert.ok(layoutPreview.includes('role="group"') && layoutPreview.includes('aria-label="Layout"'));
assert.ok(layoutPreview.includes('aria-label="Photo of pier"') && layoutPreview.includes('>Pier</span>'));
assert.ok(layoutPreview.includes('left:10%') && layoutPreview.includes('top:15%') && layoutPreview.includes('width:25%'));
assert.ok(layoutPreview.includes('rotate(-15deg)'));
assert.equal(layoutPreview.match(/aria-pressed="true"/g)?.length,1);
assert.equal(layoutPreview.match(/aria-pressed="false"/g)?.length,1);
assert.ok(!layoutPreview.includes('Not positioned') && !layoutPreview.includes('resize-handle'));
const layoutEditor = renderToStaticMarkup(h(FrameCanvas,{...canvasProps,onFrameChange(){}}));
assert.equal(layoutEditor.match(/data-slot="resize-handle"/g)?.length,1);
assert.equal(renderToStaticMarkup(h(FrameCanvas,{...canvasProps,width:0})),'');
const firstCell = {row:1,column:1};
assert.equal(cellAddress(firstCell),'A1');
assert.equal(cellAddress({row:10,column:26}),'Z10');
assert.equal(cellAddress({row:120,column:27}),'AA120');
assert.equal(cellAddress({row:18,column:16384}),'XFD18');
assert.throws(()=>cellAddress({row:0,column:2}),RangeError);
assert.throws(()=>cellAddress({row:1,column:Infinity}),RangeError);
const cellsSelected = cellBounds({row:8,column:2},{row:4,column:5});
assert.deepEqual(cellsSelected,{start:{row:4,column:2},end:{row:8,column:5}});
assert.equal(cellInRange(cellsSelected,{row:8,column:5}),true);
assert.equal(cellInRange(cellsSelected,{row:6,column:3}),true);
assert.equal(cellInRange(cellsSelected,{row:9,column:4}),false);
function CheckPages({page = 5, pages = 6, selected = [6, 4, 1], reviewed = [1, 2], canAdd = false}) {
  const checklist = usePageChecklist({
    page, pages, selected, reviewed: new Set(reviewed), onPageChange(){}, onSelectionChange(){}
  });
  return h('div', {},
    h(PageChecklist, { checklist, canAdd, labels:{
      page:'Preview', previous:'Previous', next:'Next page', overview:'Overview',
      pageLabel:n=>'Page '+n, reviewed:'Reviewed', selected:'Marked',
      include:(n,done)=>(done?'Recheck ':'Check ')+n
    }}),
    h(PageChecklist.Summary, { checklist, locale:'en', labels:{
      pages:'Checked pages', empty:'Choose pages', selected:range=>'Marked '+range, next:n=>'Review next '+n
    }})
  );
}
const pageReview = props => renderToStaticMarkup(h(CheckPages, props));
const waitingReview = pageReview({});
assert.match(waitingReview,/Review next 3/);
assert.match(waitingReview,/Check 5/);
assert.match(waitingReview,/aria-checked="false"/);
assert.match(waitingReview,/disabled/);
assert.match(pageReview({page:1}),/Recheck 1/);
assert.match(pageReview({page:1}),/aria-checked="true"/);
assert.match(pageReview({selected:[4,3,2]}),/Marked 2–4/);
assert.doesNotMatch(pageReview({selected:[3,4,6]}),/Review next/);
const onePageReview = pageReview({page:1,pages:1,selected:[],reviewed:[]});
assert.match(onePageReview,/Choose pages/);
assert.doesNotMatch(onePageReview,/Review next|Overview|Next page/);
const editorSurface = extra => renderToStaticMarkup(h(EditorSurface, {
  label: 'Notice editor', ...extra
}, h('p', {}, 'Draft text')));
const plainEditor = editorSurface({});
assert.match(plainEditor, /role="group" aria-label="Notice editor"/);
assert.match(plainEditor, /data-slot="editor-main".*Draft text/);
assert.doesNotMatch(plainEditor, /aria-keyshortcuts|editor-inspector/);
const withInspector = editorSurface({inspector:h('button',{},'Align'),onUndo(){}});
assert.match(withInspector, /aria-keyshortcuts="Control[+]z Meta[+]z"/);
assert.match(withInspector, /Draft text.*data-slot="editor-inspector".*Align/);
function SheetExample({readOnly}){
  const grid=useCellGrid();
  return h(CellGrid, {
    grid, rows:80, columns:28, label:'Readings', entryLabel:address=>'Value of '+address,
    description:'Use the arrow keys', readOnly, onCommit(){},
    getCell:(_,address)=>address==='A1'
      ? {text:'42',input:'=40+2',numeric:true}
      : {text:address,lock:address==='B1' ? 'Set by the clock' : undefined},
  });
}
const sheetView = renderToStaticMarkup(h(SheetExample,{readOnly:false}));
assert.ok(sheetView.includes('role="grid"'));
assert.ok(sheetView.includes('aria-rowcount="81"') && sheetView.includes('aria-colcount="29"'));
const activeCell = /aria-activedescendant="([^"]+)"/.exec(sheetView)?.[1];
assert.ok(activeCell?.endsWith('-A1') && sheetView.includes('id="'+activeCell+'"'));
assert.ok(sheetView.includes('aria-label="Value of A1"') && sheetView.includes('value="=40+2"'));
assert.ok(sheetView.includes('>42</td>') && sheetView.includes('title="Set by the clock"'));
assert.equal(sheetView.match(/aria-selected="true"/g)?.length,1);
assert.ok(!sheetView.includes('>AB80</td>'));
const protectedGrid=renderToStaticMarkup(h(SheetExample,{readOnly:true}));
assert.ok(!protectedGrid.includes('aria-readonly="false"'));
function Values({ readOnly }) {
  const initial = {rows: ['Morning',''],columns:[{name:'Journeys',values:[0,null]},{name:'',values:[1.75,-5]}]};
  const field = useNumberMatrix(initial);
  assert.deepEqual(field.read(), initial);
  return h(NumberMatrix, {
    field, label: 'Counts', readOnly,
    labels: {corner: 'Time', row: n => 'Row ' + n, column: n => 'Column ' + n, invalid: 'Enter a number'},
    maxLength: {row: 18, column: 24}
  });
}
const dataTable = renderToStaticMarkup(h(Values, { readOnly: true }));
assert.match(dataTable, /<caption[^>]*>Counts<[/]caption>/);
assert.equal(dataTable.match(/input[Mm]ode="decimal"/g).length, 4);
assert.equal(dataTable.match(/readOnly=""/gi).length, 8);
assert.match(dataTable, /aria-label="Journeys · Morning"[^>]*value="0"/);
assert.match(dataTable, /aria-label="Journeys · Row 2"[^>]*value=""/);
assert.match(dataTable, /aria-label="Column 2 · Row 2"[^>]*value="-5"/);
assert.match(dataTable, /aria-label="Row 1"[^>]*maxLength="18"/i);
assert.match(dataTable, /aria-label="Column 2"[^>]*maxLength="24"/i);
const updateButton=entries=>renderToStaticMarkup(h(UpdateFeed,{
  labels:{title:"Activity",trigger:count=>count?count+" unread":"Activity",markRead:"Read",read:"Seen",clear:"Clear",empty:"No updates"},
  groups:[{id:"operations",entries:[{id:"pending",state:"running",title:"In progress"}]},{id:"notices",entries}],
  onRead(){},onClear(){}
}));
const updateSummary=updateButton([{id:"seen",title:"Seen",read:true}]);
assert.match(updateSummary,/aria-label="1 unread"/);
assert.match(updateSummary,/aria-hidden="true"[^>]*>1</);
assert.doesNotMatch(updateSummary,/In progress|Seen/);
assert.match(updateButton(Array.from({length:10},(_,i)=>({id:String(i),title:"Done"}))),/aria-label="11 unread".*aria-hidden="true"[^>]*>9[+]</);
assert.match(renderToStaticMarkup(h(StatusDot,{label:"Working",state:"running"})),/data-state="running".*role="img".*aria-label="Working"/);
assert.match(renderToStaticMarkup(h(StatusDot,{state:"danger"},"Upload failed")),/aria-hidden="true".*Upload failed/);
const treeMarkup = renderToStaticMarkup(h(FileTree, {
  locale:'en', labels:{title:'Project files',loading:'Loading',empty:'No files',copy:'Copy path',close:'Close',retry:'Retry',more:'More'},
  expanded:[],onExpandedChange(){},currentPath:'map.md',onOpen(){},
  useDirectory: path => {
    assert.equal(path, '');
    return {entries:[{path:'map.md',name:'map.md',kind:'file'},{path:'current',name:'current',kind:'symlink'}]};
  }
}));
assert.match(treeMarkup,/aria-label="Project files".*role="treegrid".*aria-rowcount="2"/);
const glance = renderToStaticMarkup(h(Glance, {label: "Overview", trigger: h(Button, null, "Show notes")}, "Notes"));
assert.match(glance, /aria-haspopup="dialog"/);
assert.match(glance, /aria-expanded="false"/);
assert.match(glance, /Show notes/);
const section = (items) => renderToStaticMarkup(h(GlanceSection, {
  title: "Notes", items, initial: 2, moreLabel: n => 'Read ' + n + ' more'
}, (shown) => shown.map(label => h(GlanceRow, {key: label, label, icon: Brain, onPress() {}}))));
assert.match(section(["Aster", "Bluebell", "Cedar"]), /Notes.*Aster.*Bluebell.*Cedar/);
const shortened = section(["Aster", "Bluebell", "Cedar", "Dahlia"]);
assert.match(shortened, /Aster.*Bluebell.*Read 2 more/);
assert.doesNotMatch(shortened, /Cedar|Dahlia/);
const coordinate = renderToStaticMarkup(h(CommitField, {
  label: "Position", type: "number", value: "0", step: 0.01, onCommit() {}
}));
assert.match(coordinate, /Position.*<input[^>]*type="number"/);
assert.match(coordinate, /inputMode="decimal"/i);
assert.match(coordinate, /step="0.01"/);
assert.match(coordinate, /value="0"/);
const lines = renderToStaticMarkup(h(CommitField, {
  label: "Notes", type: "multiline", value: "First line", readOnly: true, onCommit() {}
}));
assert.match(lines, /Notes.*<textarea[^>]*readonly[^>]*>First line<[/]textarea>/i);
function VisitTime({type, value, min, max, error, name}) {
  const field = useDateTimeField({
    type, value, min, max, onValueChange() {},
    incomplete: 'Complete', inverted: 'Inverted', earliest: v => v, latest: v => v, overnight: () => 'Overnight'
  });
  return h(DateTimeField, {field, label: 'Visit', 'aria-label': name, error});
}
const visit = renderToStaticMarkup(h(VisitTime, {
  type: 'datetime-local', value: '2026-11-18T12:35:07', min: '2026-11-18T12:00', max: '2026-11-18T14:00'
}));
assert.match(visit, /Visit.*<input[^>]*type="datetime-local"/);
assert.match(visit, /value="2026-11-18T12:35:07"/);
assert.match(visit, /min="2026-11-18T12:00"/);
assert.match(visit, /max="2026-11-18T14:00"/);
assert.match(visit, /step="any"/);
assert.match(visit, /<span[^>]+id="[^"]+"[^>]*>Visit<[/]span>/);
const night = renderToStaticMarkup(h(VisitTime, {
  type: 'time', value: '02:30', min: '21:00', max: '06:00', name: 'Gate access'
}));
assert.match(night, /aria-label="Gate access"/);
assert.doesNotMatch(night, /aria-labelledby=/);
assert.match(night, /step="any"/);
const date = renderToStaticMarkup(h(VisitTime, {
  type: 'date', value: '', error: 'Select a day'
}));
assert.doesNotMatch(date, /step=/);
assert.match(date, /aria-invalid="true".*Select a day/);
function Adjustment({continuous}) {
  const field = useRangeField({
    value: 0, locale: 'en', continuous, onValueChange() {},
    scale: {min: -1, max: 1, step: 0.5, at: i => i / 2 - 1, index: v => Math.round((v + 1) * 2)},
    invalidRange: () => 'Outside', invalidStep: () => 'Between stops'
  });
  return h(RangeField, {label: 'Balance', exactLabel: 'Exact balance', field});
}
for (const continuous of [false, true]) {
  const adjustment = renderToStaticMarkup(h(Adjustment, {continuous}));
  const exact = adjustment.match(/<input[^>]*type="number"[^>]*>/)[0];
  assert.match(exact, /aria-label="Exact balance"/);
  assert.match(exact, /value="0"/);
  assert.match(exact, /min="-1"/);
  assert.match(exact, /max="1"/);
  assert.ok(exact.includes(continuous ? 'step="any"' : 'step="0.5"'));
  assert.match(adjustment, /Balance.*data-slot="slider"/);
}
const quantity = renderToStaticMarkup(h(QuantityField, {
  value: null, onValueChange() {}, min: 1, max: 10, label: 'Copies', invalidMessage: 'Outside',
  error: 'A count is required', decreaseLabel: 'Fewer copies', increaseLabel: 'More copies'
}));
assert.match(quantity, /aria-label="Fewer copies".*aria-label="More copies"/);
assert.match(quantity, /A count is required/);
assert.doesNotMatch(quantity, /Outside/);
function CountExample({value,disabled}) {
  const field = useLiveCount({value,min:0,max:6,locale:'en',disabled,onValueChange(){}});
  return h(QuantityField.Bound,{field, label:'Seats', 'aria-label':'Number of seats', invalidMessage:'Outside',
    decreaseLabel:'Fewer seats', increaseLabel:'More seats'});
}
const showCount = (value,disabled=false)=> renderToStaticMarkup(h(CountExample,{value,disabled}));
assert.match(showCount(0), /aria-label="Number of seats".*value="0"/);
assert.doesNotMatch(showCount(6), /Outside|aria-invalid="true"/);
for (const n of [null, -1, 1.5, 7]) assert.match(showCount(n),/aria-invalid="true".*role="alert".*Outside/);
assert.doesNotMatch(showCount(null,true),/Outside|aria-invalid="true"/);
const contentDialog = renderToStaticMarkup(h(ContentDialog, {
  title: 'Field notes', closeLabel: 'Close', trigger: h(Button, null, 'Read note')
}, 'Private note'));
assert.match(contentDialog, /aria-haspopup="dialog"/);
assert.match(contentDialog, /aria-expanded="false"/);
assert.match(contentDialog, /Read note/);
assert.doesNotMatch(contentDialog, /Private note/);
const segments = (value, other) => ({
  value, options: [{value, label: 'Hide'}, {value: other, label: 'Show', detail: '3', 'aria-label': 'Show three'}],
  onValueChange() {}
});
for (const options of [segments(0, 1), segments(false, true)]) {
  const radio = renderToStaticMarkup(h(SegmentedControl, options));
  assert.match(radio, /aria-checked="true"[^>]*>[^]*Hide</);
  assert.match(radio, /aria-checked="false"[^>]*aria-label="Show three"/);
  assert.equal((radio.match(/data-slot="item-highlight"/g) ?? []).length, 1);
  assert.doesNotMatch(renderToStaticMarkup(h(SegmentedControl, {...options, value: null})), /aria-checked="true"|item-highlight/);
}
const palette = value => renderToStaticMarkup(h(ColorPalette, {
  value, label:'Accent', pickLabel:'Choose color', hexLabel:'Hex', onValueChange(){},
  options:[
    {value:'#aaccee',label:'Sky',preview:'#113355'},
    {value:'#AACCEE',label:'Duplicate'},
    {value:'#cc0000',label:'Red'},
  ]
}));
const sky = palette('#AACCEE');
assert.equal(sky.match(/role="radio"/g)?.length, 2);
assert.equal(sky.match(/aria-checked="true"/g)?.length, 1);
assert.ok(sky.includes('aria-label="Sky"') && sky.includes('background-color:#113355'));
assert.ok(!sky.includes('Duplicate') && sky.includes('value="#AACCEE"'));
const customColor = palette('#114477');
assert.doesNotMatch(customColor,/aria-checked="true"/);
assert.ok(customColor.includes('aria-label="Choose color"') && customColor.includes('aria-label="Hex"'));
const preference = segmented => renderToStaticMarkup(h(SettingChoice, {label: 'Notes', segmented, ...segments(0, 1)}));
assert.match(preference(true), /Notes.*role="radiogroup"/);
assert.match(preference(false), /Notes.*role="combobox".*Hide/);
const quiet = renderToStaticMarkup(h(SettingGroup, {
  label: 'Quiet days', description: 'Mute reminders', error: 'Choose a day'
}, 'Saturday'));
const describedBy = quiet.match(/aria-describedby="([^"]+)"/)[1].split(' ');
assert.equal(describedBy.length, 2);
assert.ok(quiet.includes('id="' + describedBy[0] + '"') && quiet.includes('id="' + describedBy[1] + '"'));
const fields = (rows, disabled) => renderToStaticMarkup(h(FieldList, {
  rows, disabled, maxRows: 2, createRow: () => '', onRowsChange() {},
  addLabel: 'Add an item', removeLabel: position => 'Remove item ' + position
}, row => h('input', {defaultValue: row})));
assert.doesNotMatch(fields([]), /<ol|Remove item|disabled/);
const pair = fields(['Hill', 'Bridge']);
assert.match(pair, /<ol.*<li.*Hill.*aria-label="Remove item 1".*<li.*Bridge.*aria-label="Remove item 2"/);
assert.match(pair, /<button[^>]* disabled[^>]*>[^]*Add an item/);
assert.equal((fields(['Hill'], true).match(/<button[^>]* disabled/g) ?? []).length, 2);
const play = (index, count) => renderToStaticMarkup(h(Playback, {suppressTransitions: true},
  h(Playback.Controls, {
    label: 'Walk', count, index, onIndexChange() {},
    labels: {play: 'Begin', pause: 'Pause', previous: 'Before', next: 'After', restart: 'Start over'}
  })
));
assert.doesNotMatch(play(0, 1), /<button/);
const beginning = play(0, 3);
const finish = play(2, 3);
assert.match(beginning, /data-reduce-motion="true".*role="group" aria-label="Walk"/);
const stepButton = (html, name) => html.match(/<button[^>]+>/g).find(button => button.includes('aria-label="' + name + '"'));
const disabledStep = / disabled[ =>]|aria-disabled="true"/;
assert.match(stepButton(beginning, 'Before'), disabledStep);
assert.doesNotMatch(stepButton(beginning, 'After'), disabledStep);
assert.doesNotMatch(stepButton(finish, 'Before'), disabledStep);
assert.match(stepButton(finish, 'After'), disabledStep);
assert.doesNotMatch(stepButton(finish, 'Start over'), disabledStep);
const pathStops = renderToStaticMarkup(h(Flow, {
  'aria-label': 'Stops', value: 2, onValueChange() {},
  items: [{label: 'Pier', detail: 'Board here'}, {label: 'Bridge', detail: 'Look left'}]
}));
assert.match(pathStops, /Look left/);
assert.doesNotMatch(pathStops, /Board here/);
const level = renderToStaticMarkup(h(Diagram, {
  label: 'Water', width: 240, height: 160, shapes: [],
  handle: {axis:'y', label:'Level', min:-20, max:20, value:0, step:1, start:140, end:20, cross:120, onValueChange() {}}
}));
assert.match(level, /translate[(]120 80[)]" role="slider" aria-label="Level"/);
assert.match(level, /aria-valuenow="0".*aria-orientation="vertical"/);
const comments = [
  {id: 'first', author: 'Lee', time: '08:00', text: 'Meet outside?'},
  {id: 'last', author: 'Maria', time: '10:00', text: 'See you there.'}
];
const thread = defaultOpen => renderToStaticMarkup(h(CommentThread, {
  subject: 'Party', messages: comments, quote: 'At the south gate', defaultOpen
}));
const closedThread = thread(false);
assert.match(closedThread, /10:00/);
assert.match(closedThread, /Meet outside/);
assert.doesNotMatch(closedThread, /See you there|08:00|At the south gate/);
const discussion = thread(true);
assert.match(discussion, /At the south gate.*<ol.*Lee.*08:00.*Meet outside.*Maria.*10:00.*See you there/);
assert.equal(discussion.split('Meet outside').length, 2);
assert.equal(renderToStaticMarkup(h(CommentList, {messages: []})), '');
const rich = renderToStaticMarkup(h(CommentList, {messages: comments, renderText: text => h('b', null, text)}));
assert.ok(rich.includes('<b>See you there.</b>'));
const comment = (value, submitDisabled) => renderToStaticMarkup(h(CommentForm, {
  labels: {field: 'Reply', actions: 'Reply actions', submit: 'Post'},
  value, submitDisabled, onValueChange() {}, onSubmit() {}, limit: {max: 3, message: 'Too long'}
}));
assert.match(comment('    '), /<button[^>]*disabled/);
assert.match(comment('yes', true), /<textarea[^>]*>yes.*<button[^>]*disabled/);
assert.doesNotMatch(comment('yes', true), /<textarea[^>]*(disabled|readonly)/);
assert.doesNotMatch(comment(' yes '), /Too long|<button[^>]*disabled/);
assert.match(comment(' yes '), /> yes </);
assert.match(comment('okay'), /Too long/);
const saving = renderToStaticMarkup(h(ReviewNoteEditor, {
  text: 'local draft', savedText: 'last saved', isPending: true,
  labels: {field: 'Note', placeholder: 'Add note', save: 'Save', cancel: 'Cancel'},
  takesFocus: () => false, onTextChange() {}, onSave() {}, onCancel() {}
}));
assert.match(saving, /<textarea[^>]*readonly[^>]*>local draft/i);
assert.doesNotMatch(saving, /<textarea[^>]*disabled|last saved/i);
const openFigure = renderToStaticMarkup(h(FigureViewer, {
  label:'Ferry route',
  labels:{open:'Expand route',pan:'Pan',close:'Close',zoomIn:'Zoom in',
    zoomOut:'Zoom out',fit:'Fit',actualSize:'Actual size'},
},h('svg',{width:1040,height:220},h('text',null,'Pier'))));
assert.match(openFigure,/aria-label="Expand route"/);
assert.match(openFigure,/aria-haspopup="dialog"/);
assert.doesNotMatch(openFigure,/Pier|role="dialog"|figure-camera/);
const placeLine = renderToStaticMarkup(h(ContextBar, {
  label:'Working environment', actions:h(Button, null, 'Find'),
}, h(ContextBar.Item, {icon:Brain, label:'Branch', value:'main'}),
h(ContextBar.Item, {icon:Brain, label:'Folder', value:'reports', fullValue:'/coast/reports'}),
h(ContextBar.Trigger, {icon:Brain, 'aria-label':'Change site', 'aria-haspopup':'menu'},'Pier')));
assert.match(placeLine,/role="group" aria-label="Working environment"/);
assert.match(placeLine,/Branch.*main.*reports.*Pier.*Find/);
assert.match(placeLine,/aria-label="Folder"[^>]+tabindex="0"/i);
assert.doesNotMatch(placeLine,/aria-label="Branch"[^>]+tabindex="0"/i);
assert.match(placeLine,/aria-label="Change site"/);
const editControls = extra => renderToStaticMarkup(h(EditBar, {
  label:'Edit note', editor:{current:null}, target:0, status:'Three changes',
  undo:{label:'Undo',onClick(){}},
  discard:{label:'Discard',title:'Discard updates?',description:'The edits will be lost.',cancelLabel:'Cancel',invalidated:'Check your edits.',onConfirm(){}},
  action:{label:'Save',validate:true,onClick(){}},...extra
}));
const edits = editControls();
assert.match(edits,/role="group".*aria-label="Edit note"/);
assert.match(edits,/aria-label="Undo".*role="status".*Three changes.*aria-haspopup="dialog".*Discard.*Save/);
assert.equal(editControls({target:undefined}),'');
const checkingEdits = editControls({target:{},undo:undefined, action:{label:'Review changes',onClick(){}}});
assert.match(checkingEdits,/Review changes/);
assert.doesNotMatch(checkingEdits,/Undo|Save/);
assert.match(editControls({isPending:true}),/aria-busy="true"/);
const toggleSetting = extra => renderToStaticMarkup(h(SettingSwitch, {
  label:'Number weeks', checked:true, onCheckedChange(){}, ...extra
}));
const savedSwitch = toggleSetting({description:'Local calendar', action:h(Button,{},'Restore')});
assert.match(savedSwitch,/Number weeks.*Local calendar.*Restore.*role="switch"/);
assert.match(savedSwitch,/aria-checked="true"/);
assert.equal(savedSwitch.match(/role="switch"/g)?.length,1);
const disabledSwitch = toggleSetting({checked:false, disabled:true, hint:'Calendar locked'});
assert.match(disabledSwitch,/aria-checked="false"/);
assert.match(disabledSwitch,/disabled/);
assert.match(disabledSwitch,/Calendar locked/);
const failedSwitch = toggleSetting({error:'Save failed',hint:'Previous hint'});
assert.match(failedSwitch,/role="alert".*Save failed/);
assert.doesNotMatch(failedSwitch,/Previous hint/);
const sampleMarkup = value => renderToStaticMarkup(h(ColorSample, {
  name:'Estuary', value, labels:{copyHex:'Copy hexadecimal',copyRgb:'Copy RGB',copied:'Copied'}
}));
const sampleHex = sampleMarkup('#07b');
assert.match(sampleHex,/aria-label="Estuary"/);
assert.match(sampleHex,/#0077BB.*Copy hexadecimal.*rgb[(]0, 119, 187[)].*Copy RGB/);
assert.equal(sampleHex, sampleMarkup('#0077BB'));
assert.throws(() => sampleMarkup('not a color'), /hex color/);
const themeMarkup = value => renderToStaticMarkup(h(ThemeChoice, {
  label:'Theme', value, search:{label:'Find themes',empty:'No themes'}, onValueChange(){},
  options:[
    {value:'auto', label:'System', colors:{light:'#f8f8f8',dark:'#303030'}},
    {value:'ocean', label:'Ocean', colors:{background:'#112233',surface:'#345678',accent:'#00bdce'}}
  ]
}));
assert.match(themeMarkup('auto'),/data-slot="theme-preview".*#303030.*#f8f8f8/);
assert.match(themeMarkup('ocean'),/data-slot="theme-preview".*#112233.*#345678.*#00bdce/);
const savedInput = extra => renderToStaticMarkup(h(SavedValueField, {
  label:'Key', labels:{ clear:'Remove key', keep:'Keep key', cleared:'Removed on save' },
  placeholder:'Already saved', onChange(){}, ...extra,
}));
const savedSecret = { secret:{showLabel:'Show draft', hideLabel:'Hide draft'}, saved:true };
const maskedSaved = savedInput(savedSecret);
assert.match(maskedSaved,/type="password"/);
assert.match(maskedSaved,/placeholder="Already saved"/);
assert.match(maskedSaved,/Remove key/);
assert.doesNotMatch(maskedSaved,/Show draft|Keep key/);
assert.doesNotMatch(savedInput({...savedSecret, saved:false}),/Remove key|Keep key/);
const removal = savedInput({...savedSecret, change:{op:'clear'}});
assert.match(removal,/Keep key/);
assert.match(removal,/placeholder="Removed on save"/);
assert.doesNotMatch(removal,/Remove key|Show draft/);
assert.match(savedInput({...savedSecret, change:{op:'set',value:'draft'}}),/Show draft/);
assert.ok(savedInput({saved:'east'}).includes('>east</textarea>'));
assert.doesNotMatch(savedInput({saved:'east', change:{op:'set', value:''}}),/east|Keep key|Removed on save/);
const draftKey = extra => renderToStaticMarkup(h(SecretField, {
  value:'sample-only', onChange(){}, showLabel:'Check draft', hideLabel:'Mask draft', ...extra,
}));
const maskedKey = draftKey({});
assert.match(maskedKey, /type="password"/);
assert.match(maskedKey, /autocomplete="off"/i);
assert.match(maskedKey, /spellcheck="false"/i);
assert.match(maskedKey, /aria-label="Check draft"/);
assert.match(maskedKey, /type="button"/);
assert.doesNotMatch(maskedKey, /Mask draft/);
const storedKey = draftKey({value:'', placeholder:'Already saved'});
assert.match(storedKey, /placeholder="Already saved"/);
assert.doesNotMatch(storedKey, /<button/);
assert.doesNotMatch(draftKey({disabled:true}), /<button/);
const directoryInput = extra=>renderToStaticMarkup(h(FolderField,{
  label:'Working folder',paths:['/survey/west','/survey/east'],
  onValueChange(){},value:'/drafts/Field Notes',...extra,
}));
const exactFolder=directoryInput({error:'Not available'});
assert.match(exactFolder,/Working folder/);
assert.match(exactFolder,/aria-invalid="true"/);
assert.match(exactFolder,/value="[/]drafts[/]Field Notes"/);
assert.match(exactFolder,/role="alert".*Not available/);
assert.match(exactFolder,/<svg/);
const freeFolder = directoryInput({paths:undefined});
assert.match(freeFolder,/value="[/]drafts[/]Field Notes"/);
assert.doesNotMatch(freeFolder,/<svg|role="alert"/);
const viewMenu = renderToStaticMarkup(h(ChoiceMenu, {
  label: 'View', value: 'current', isPending: true, onValueChange() {},
  options: [{value: 'past', label: 'Earlier'}, {value: 'current', label: 'Today', detail: '12:30'}]
}));
assert.match(viewMenu, /aria-label="View: Today"/);
assert.match(viewMenu, /aria-busy="true"/);
assert.doesNotMatch(viewMenu, /Earlier|12:30/);
const targetMenu = renderToStaticMarkup(h(ChoiceMenu, {
  label: 'Location', trigger:h(Button,{'aria-label':'Change folder'},'North'),
  value:undefined, options:[], loadingLabel:'Reading folders', icon:Brain,
  action:{label:'New folder', icon:Brain, onOpen(){}}, onValueChange(){}
}));
assert.equal(targetMenu.match(/<button /g)?.length, 1);
assert.match(targetMenu,/aria-haspopup="menu"/);
assert.match(targetMenu,/aria-label="Change folder"/);
assert.doesNotMatch(targetMenu,/Reading folders|New folder/);
const copyChoices=items=>renderToStaticMarkup(h(CopyMenu,{items,label:'Copy',copiedLabel:'Copied'}));
assert.equal(copyChoices([]),'');
const noteChoice={label:'Copy note',material:()=>assert.fail('Read the note before activation')};
const directCopy=copyChoices([noteChoice]);
assert.match(directCopy,/Copy note/);
assert.doesNotMatch(directCopy,/aria-haspopup="menu"/);
const chooseCopy=copyChoices([noteChoice,{label:'Copy title',material:'Private title'}]);
assert.match(chooseCopy,/aria-haspopup="menu"/);
assert.doesNotMatch(chooseCopy,/Private title|Copy note/);
const resultView=source=>renderToStaticMarkup(h(Readout,{
 copyLabel:'Copy measurement',copiedLabel:'Copied',missingLabel:'Unmeasured',...source
}));
const crossingLength=resultView({
  metric:{label:'Duration',value:'21.00',unit:'min'},
  change:{label:'Since yesterday',value:'−3',unit:'min'}
});
assert.match(crossingLength,/Duration.*21[.]00.* min.*Copy measurement.*Since yesterday.*−3.* min/);
const namedReadings=resultView({entries:[
 {label:'Load',value:'0',unit:'%'},{label:'Heading',value:undefined,unit:'°'}
]});
assert.match(namedReadings,/Load.*>0<.*%.*Heading.*Unmeasured/);
assert.doesNotMatch(namedReadings,/°/);
assert.equal(namedReadings.match(/aria-label="Copy measurement"/g)?.length,1);
assert.match(resultView({parts:['At ',{value:'08:10'},'.']}),/dir="auto".*At <bdi[^>]*>08:10<[/]bdi>[.]/);
const waitingReading=resultView({parts:['At ',{value:undefined},'.']});
assert.match(waitingReading,/Unmeasured/);
assert.doesNotMatch(waitingReading,/At |Copy measurement/);
assert.equal(resultView({entries:[]}),"");
const weekChoices=locale=>renderToStaticMarkup(h(WeekdayField,{
 label:'Quiet days',locale,value:[6,0],onValueChange(){}
}));
assert.equal(formatWeekday('en',0,'long'),'Sunday');
assert.equal(formatWeekday('zh-CN',1,'short'),'周一');
const localWeek=weekChoices('en-US');
assert.equal(localWeek.match(/aria-pressed="true"/g)?.length,2);
assert.equal(localWeek.match(/aria-pressed="false"/g)?.length,5);
assert.match(localWeek,/aria-label="Sunday".*aria-label="Monday".*aria-label="Saturday"/);
assert.match(weekChoices('de-DE'),/aria-label="Montag".*aria-label="Samstag".*aria-label="Sonntag"/);
const fieldChoices=options=>renderToStaticMarkup(h(ChoiceField,{
 label:'File format',compact:true,value:['doc'],hint:'Choose one.',empty:'No formats',onValueChange(){},options
}));
const annotatedOptions=fieldChoices([{value:'doc',label:'DOCX'}, {value:'pdf',label:'PDF',description:'Needs a preview',disabled:true}]);
assert.match(annotatedOptions,/aria-label="PDF"/);
assert.match(annotatedOptions,/aria-description="Needs a preview"/);
assert.match(annotatedOptions,/>Needs a preview<.*Choose one/);
assert.match(fieldChoices([]),/role="status".*No formats/);
const choices = multiple => renderToStaticMarkup(h(ChoiceList, {
  'aria-label': 'Formats', multiple, value: ['doc'], numbered: true, onValueChange() {},
  options: [
    {value: 'doc', label: 'DOCX', description: 'Editable', note: 'Suggested'},
    {value: 'zip', label: 'ZIP', disabled: true, content: h('strong', null, 'Archive')}
  ]
}));
for(const multiple of [false, true]) {
  const html = choices(multiple);
  const rows = html.match(/<button[^>]*>/g);
  assert.equal(rows.length, 2);
  assert.ok(rows[0].includes(multiple ? 'role="checkbox"' : 'role="radio"'));
  assert.match(rows[0], /aria-checked="true"/);
  assert.match(rows[0], /aria-description="Suggested · Editable"/);
  assert.match(rows[1], / disabled=""/);
  assert.match(rows[1], /aria-label="ZIP"/);
  assert.ok(html.includes('<strong>Archive</strong>'));
}
const changedFiles = Array.from({ length: 7 }, (_, i) => ({path: 'file' + i + '.ts', onOpen() {}}));
const summaryFiles = files => renderToStaticMarkup(h(FileChanges, {
  title: 'Changed files', files, moreLabel: count => 'Show ' + count + ' files', review: { label: 'View changes', onOpen() {} }
}));
assert.equal(summaryFiles([]), '');
assert.match(summaryFiles(changedFiles), /View changes.*file3.ts.*Show 3 files/);
assert.doesNotMatch(summaryFiles(changedFiles), /file4.ts/);
const fiveFiles = summaryFiles(changedFiles.slice(0,5));
assert.match(fiveFiles, /file4.ts/);
assert.equal(fiveFiles.match(/<button [^>]*tabindex="0"/gi)?.length, 6);
assert.doesNotMatch(summaryFiles([{path: 'gone.ts', status: 'Deleted'}]), /View changes|<button /);
const fileHits = renderToStaticMarkup(h(FileMatches, {
  label: 'Results', onOpen() {}, highlight: {words: ['a.b+', ''], ignoreCase: true},
  hits: [{path: 'speed.ts', line: 5, text: 'code A.b+'}, {path: 'time.ts'}, {path: 'speed.ts', line: 29, text: 'Axbb'}],
  more: 'More matches'
}));
assert.equal(fileHits.match(/<button /g)?.length, 4);
assert.equal(fileHits.match(/<button [^>]*tabindex="0"/gi)?.length, 1);
assert.equal(fileHits.match(/<mark /g)?.length, 1);
assert.match(fileHits, /<mark [^>]*>A[.]b[+]<.mark>.*Axbb.*time.ts.*More matches/);
const suggestion = renderToStaticMarkup(h(FileResult, {path: 'docs/notes.md'}));
assert.match(suggestion, /class="sr-only">docs\\/notes.md</);
const currentFile = 'work/production/current/index.ts';
const files = [
  {path: currentFile, added: 2, removed: 1},
  {path: 'work/review/current/index.ts', added: 1, removed: 0},
  {path: 'docs/later.md', status: 'Renamed', added: 0, removed: 0, previous: {path: 'docs/earlier.md', label: 'Renamed from'}},
];
console.log(renderToStaticMarkup(h(DiffFileList, {files, label: 'Changed files', onSelect() {}})));
const readPatch = (file, patches) => renderToStaticMarkup(h(PatchReader, {
  file: {...file, patches}, layout: 'unified', onLayoutChange() {},
  labels: {wrap: 'Wrap line', unwrap: 'Unwrap line', split: 'Compare columns', binary: 'Binary file', noTextChanges: 'No lines'}
}));
const withoutText = {kind:'metadata'};
const renamedPatch = readPatch(files[2], [withoutText]);
assert.match(renamedPatch, /later.md.*Renamed from.*earlier.md/);
assert.doesNotMatch(renamedPatch, /No lines|Compare columns|Wrap line/);
const binaryPatch = readPatch({path:'image.png', binary:true}, [{kind:'binary'}]);
assert.match(binaryPatch, /Binary file/);
assert.doesNotMatch(binaryPatch, /Wrap line|Compare columns|diff-stat/);
const modeOnly = readPatch({path:'run', added:0, removed:0}, [withoutText]);
assert.match(modeOnly, /No lines/);
assert.doesNotMatch(modeOnly, /diff-stat|Compare columns/);
const replacedPatch = readPatch(files[0], ['deleted text','added text'].map(source=>({source,kind:'single'})));
assert.match(replacedPatch, /Wrap line.*deleted text.*added text/);
assert.doesNotMatch(replacedPatch, /Compare columns/);
assert.equal(replacedPatch.match(/aria-label="Wrap line"/g)?.length, 1);
const comparedPatch = readPatch(files[0], [{kind:'comparison',source:'both sides'}]);
assert.match(comparedPatch, /Compare columns.*Wrap line.*both sides/);
const stepWords = {
  title:'Report checks', status: status => 'State ' + status,
  progress: (position, total) => 'Step '+position+' of '+total,
  complete: (done, total) => 'Done '+done+' of '+total
};
const summarize = items => renderToStaticMarkup(h(StepSummary, { items, labels:stepWords }));
const phases = [{ description:'Read',status:'pending' },{ description:'Check',status:'in_progress' },{ description:'Save',status:'completed' }];
assert.equal(summarize([]), '');
assert.match(summarize(phases), /aria-label="Check — Step 2 of 3"/);
assert.match(summarize([phases[2],phases[0]]), /aria-label="Read — Step 2 of 2"/);
assert.match(summarize([phases[2]]), /aria-label="Done 1 of 1"/);
const historySteps = renderToStaticMarkup(h(Steps, {items:phases, statusLabel:stepWords.status, resting:true}));
assert.match(historySteps, /<ol role="list"/);
assert.equal(historySteps.match(/aria-current="step"/g)?.length,1);
assert.match(historySteps, /State pending.*Read.*State in_progress.*Check.*State completed.*Save/);
const makeRail = (items,current) => renderToStaticMarkup(h(JumpRail, {
  label:'Journal', items, current, itemLabel: index => 'Entry '+index, onJump() {}
}));
const marks = [{ id:'dawn',title:'Mist' },{ id:'noon' },{ id:'dusk',description:'The beacon' }];
assert.equal(makeRail(marks.slice(0,1),'dawn'), '');
const rail = makeRail(marks, 'noon');
assert.match(rail, /role="toolbar"/);
assert.match(rail, /aria-label="Entry 1 · Mist"/);
assert.match(rail, /aria-label="Entry 2"[^>]*aria-current="location"/);
assert.equal(rail.match(/tab[Ii]ndex="0"/g)?.length, 1);
const unknownLocation = makeRail(marks, 'gone');
assert.equal(unknownLocation.match(/tab[Ii]ndex="0"/g)?.length, 1);
assert.doesNotMatch(unknownLocation, /aria-current=/);
const reading = renderToStaticMarkup(h(TableReader, {
  labels: { content: 'Departures', expand: 'Expand departures', viewFull: 'View all departures', preview: 'Timetable', close: 'Close', rows: String },
  copy: { label: 'Copy departures', copiedLabel: 'Copied', material: 'Authored source' },
}, h('thead', null, h('tr', null, h('th', {scope:'col'}, 'Destination'))),
h('tbody', null, h('tr', null, h('td', null, 'East pier')))));
assert.match(reading, /aria-label="Expand departures"/);
assert.match(reading, /aria-label="Copy departures"/);
assert.equal(reading.match(/<table\\b/g)?.length, 1);
assert.match(reading, /<thead>.*Destination.*<tbody>.*East pier/);
assert.doesNotMatch(reading, /Authored source|View all departures/);
const strip = renderToStaticMarkup(h(ToolStrip, {label:'Page tools'},
  h(ToolStrip.Action,{label:'Previous',icon:Brain,disabled:true}),
  h(ToolStrip.Action,{label:'Next',onClick(){}}),
  h(ToolStrip.Link,{label:'Open page',icon:Brain,href:'https://example.org/'}),
  h(ToolStrip.Toggle,{label:'Live',pressed:true,pressedLabel:'Stop',onPressedChange(){}}),
  h(ToolStrip.Toggle,{label:'Share','aria-haspopup':'dialog',pressed:false,onPressedChange(){}}),
));
assert.match(strip,/role="toolbar"/);
assert.match(strip,/aria-label="Page tools".*aria-label="Previous".*Next/);
assert.match(strip,/<a .*aria-label="Open page".*rel="noreferrer noopener"/);
assert.match(strip,/aria-pressed="true".*Stop/);
assert.match(strip,/aria-haspopup="dialog".*Share/);
const toolLabel = renderToStaticMarkup(h(ToolButton, {
  label:'Field notes',detail:'Today',actionLabel:'Choose notes','aria-haspopup':'dialog',
}));
assert.match(toolLabel,/aria-label="Field notes, Today, Choose notes"/);
assert.match(toolLabel,/>Field notes<.*>Today</);
const exitMode = renderToStaticMarkup(h(ToolButton,{label:'Notes',actionLabel:'Exit Notes'}));
assert.match(exitMode,/aria-label="Exit Notes"/);
assert.doesNotMatch(exitMode,/<svg|aria-haspopup/);
const modes = renderToStaticMarkup(h(ModeMenu, {
  label:'Default mode',value:'edit',options:[{value:'edit',label:'Write',description:'Make changes',icon:Brain}],
  trigger:{label:'Read only',actionLabel:'Change mode',icon:Brain},async onApply(){},
}));
assert.match(modes,/aria-label="Read only, Change mode"/);
assert.match(modes,/aria-haspopup="menu"/);
assert.match(modes,/role="status"/);
assert.doesNotMatch(modes,/Default mode|Make changes|Write|aria-busy="true"/);
const launchGroups = [
  [{id:'notes',title:'Field notes',icon:Brain}],
  [],
  [{id:'map',title:'River map',icon:Brain}],
];
const launch = groups => renderToStaticMarkup(h(ViewLauncher, {
  label:'Open a view', moreLabel:'More views',groups,onOpen(){},
}));
assert.equal(launch([[],[]]),'');
assert.match(launch(launchGroups),/<nav aria-label="Open a view".*Field notes.*aria-haspopup="menu".*More views/);
assert.doesNotMatch(launch(launchGroups),/River map/);
const onlyViews = launch(launchGroups.slice(1));
assert.match(onlyViews,/River map/);
assert.doesNotMatch(onlyViews,/More views|aria-haspopup="menu"/);
const menuViews = (groups,currentId) => renderToStaticMarkup(h(ViewMenu, {
  label:'Open a view',groups,currentId,onOpen(){},
}));
assert.equal(menuViews([[]]),'');
assert.match(menuViews(launchGroups),/data-view-menu="open"/);
assert.doesNotMatch(menuViews(launchGroups),/Field notes/);
assert.match(menuViews(launchGroups,'notes'),/data-view-menu="switch"/);
const panes = selection => renderToStaticMarkup(h(SplitView,{
  items:['pier','boat','beacon'].map(value=>({value,label:value})),
  label:'Open notes',allLabel:'All notes',selection,onSelectionChange(){},
  splitLabel:'Read two notes',singleLabel:'Read one note'
}, item=>h('section',{'aria-label':item.label},h(Visibility))));
const together = panes({active:'boat',beside:'pier'});
assert.match(together,/aria-label="Read one note"/);
assert.match(together,/aria-label="pier"><output>content-visible.*aria-label="boat"><output>content-visible.*hidden="".*aria-label="beacon"><output>content-hidden/);
const alone = panes({active:'beacon'});
assert.match(alone,/aria-label="Read two notes"/);
assert.equal(alone.match(/<output>content-hidden/g)?.length,2);
assert.match(alone,/aria-label="beacon"><output>content-visible/);
const weekendService=renderToStaticMarkup(h(SwitchMatrix,{
 label:'Weekend service',name:'Place',rows:['Mill','Pier'],identify:place=>({id:place,title:place,description:'Stop at '+place}),
 columns:[{id:'sat',label:'Saturday'},{id:'sun',label:'Sunday'}],
 control:(place,day)=>({label:place+' '+day,checked:day==='sat',disabled:place==='Mill',onCheckedChange(){}})
}));
assert.match(weekendService,/aria-label="Weekend service".*scope="col".*Place.*Saturday.*Sunday/);
assert.equal(weekendService.match(/role="switch"/g)?.length,4);
assert.equal(weekendService.match(/aria-checked="true"/g)?.length,2);
assert.equal(weekendService.match(/>Saturday</g)?.length,3);
assert.match(weekendService,/scope="row".*Stop at Mill.*aria-label="Mill sat".*aria-label="Mill sun".*aria-label="Pier sat".*aria-label="Pier sun"/);
const resourceURI = 'https://example.test/notes/first';
const resourceMarkup = props=>renderToStaticMarkup(h(ResourceLink,{uri:resourceURI,...props}));
const namedSource = resourceMarkup({title:'First ferry',description:'Six bicycles'});
assert.match(namedSource,/href="https:[/][/]example[.]test[/]notes[/]first".*target="_blank".*rel="noopener noreferrer".*First ferry.*<svg.*<[/]a>.*dir="ltr".*example[.]test.*Six bicycles/);
for (const title of [undefined,resourceURI,'  ']) {
  const single = resourceMarkup({title});
  assert.equal(single.split(resourceURI).length,3);
  assert.doesNotMatch(single,/dir="ltr"/);
}
for (const uri of ['urn:river:0530','/notes/first','https://','file:///notes','javascript:void(0)','https://person@example.test/notes','http://:pass@example.test']) {
  const textOnly = resourceMarkup({uri,title:'Crossing'});
  assert.ok(textOnly.includes('Crossing') && textOnly.includes(uri));
  assert.doesNotMatch(textOnly,/<a |<svg/);
}
const outside = renderToStaticMarkup(h(Link.External,{href:'http://example.test',quiet:true}));
assert.match(outside,/href="http:[/][/]example[.]test[/]".*>http:[/][/]example[.]test.*<svg/);

const shortEntry = props=>renderToStaticMarkup(h(LimitedTextField,{
 label:'Trip',value:'A🚢',onValueChange(){},maxLength:3,limitLabel:'Length limit reached.',...props
}));
assert.match(shortEntry(),/Trip.*3 [/] 3.*role="status".*Length limit reached[.].*<input.*maxLength="3"/i);
const lineEntry=shortEntry({rows:3,value:'A\\r\\nB',maxLength:4,hint:'A short note'});
assert.match(lineEntry,/3 [/] 4.*<textarea.*A short note/is);
assert.doesNotMatch(lineEntry,/Length limit reached/);
assert.match(shortEntry({value:'port',error:'Too long'}),/4 [/] 3.*value="port".*Too long/);
const rawDetails = children=>renderToStaticMarkup(h(SourceDetails, {
 summary:'Source record',language:'json',labels:{copy:'Copy raw',copied:'Copied',wrap:'Wrap raw',unwrap:'Unwrap raw'}
},children));
const closedSource=rawDetails(()=>assert.fail('A closed disclosure formatted its record'));
assert.match(closedSource,/aria-expanded="false".*Source record/);
assert.doesNotMatch(closedSource,/Copy raw|Wrap raw|data-slot="code-frame"/);
assert.doesNotMatch(rawDetails('not yet opened'),/not yet opened/);
const pierValues = [{id:'west',name:'West',count:0},{id:'east',name:'East',count:'7.00000000000000001'},{id:'none'}];
const valueTable = (props={})=>renderToStaticMarkup(h(ValueTable,{
 label:'Ferry counts',rows:pierValues,rowKey:row=>row.id,missingLabel:'Not recorded',
 columns:[{label:'Pier',field:'code',isRowHeader:true,value:row=>row.name},{label:'Count',field:'rides',numeric:true,value:row=>row.count}],...props
}));
const plainValues=valueTable();
assert.match(plainValues,/scope="row".*West.*>0<.*East.*7[.]00000000000000001.*Not recorded/);
assert.doesNotMatch(plainValues,/aria-pressed|aria-sort|aria-haspopup|>code<|>rides</);
const chosenValues=valueTable({
 sorting:{value:{column:1,descending:true},compare:(a,b,order)=>order.descending?Number(b.count??-1)-Number(a.count??-1):0,onChange(){}},
 selection:{value:'west',onChange(){},unnamedLabel:i=>'Select row '+i},
 source:{label:'Original row',details:'Counts.csv',index:row=>row.id},
 copy:{label:'Actions',table:'Copy all',row:'Copy row'}
});
assert.match(chosenValues,/aria-label="Actions".*Counts[.]csv.*>code<.*aria-sort="descending".*>rides<.*Original row/);
assert.match(chosenValues,/East.*aria-pressed="true".*West.*aria-label="Select row 3"/);
assert.deepEqual(pierValues.map(row=>row.id),['west','east','none']);
const flowReport = (maximum,rows=[6,0,undefined]) => renderToStaticMarkup(h(ReportTable,{
  label:'Crossings',rows,rowKey:n=>String(n),
  name:{label:'Departure',render:n=>'Trip '+String(n)},
  columns:[{id:'count',label:'Passengers',numeric:true,sort:'descending',onSort(){},render:n=>n??'Missing'}],
  compare:{value:n=>n,maximum},details:n=>'Details '+String(n)
}));
const crossingReport=flowReport();
assert.match(crossingReport,/aria-label="Crossings"/);
assert.match(crossingReport,/scope="col".*Departure.*aria-sort="descending".*Passengers/);
assert.match(crossingReport,/scope="row".*aria-expanded="false".*Trip 6/);
assert.match(crossingReport,/>0<.*Missing/);
assert.equal(crossingReport.match(/width:100%/g)?.length,1);
assert.match(flowReport(12),/width:50%/);
assert.doesNotMatch(flowReport(undefined,[0,undefined]),/style="width:[0-9.]+%|NaN|Infinity/);
const readings = (value, waiting=[]) => renderToStaticMarkup(h(ContentTabs, {
  label:'Field notes',value,onValueChange(){},pending:'Loading notes',
  items:['Dawn','Noon','Night'].map((label,id)=>({value:id,label,disabled:waiting.includes(id),content:'Read '+id}))
}));
const firstReading=readings(0);
assert.match(firstReading,/role="tablist".*aria-label="Field notes"/);
assert.equal(firstReading.match(/role="tab"/g)?.length,3);
assert.equal(firstReading.match(/role="tab" aria-selected="true"/g)?.length,1);
assert.match(firstReading,/role="tabpanel".*Read 0/);
assert.doesNotMatch(firstReading,/Loading notes|Read 1|Read 2/);
assert.match(readings(1,[1]),/role="tabpanel".*Read 0/);
assert.match(readings(2,[0]),/role="tabpanel".*Read 2/);
assert.match(readings(6,[0]),/role="tabpanel".*Read 1/);
const noReading=readings(1,[0,1,2]);
assert.match(noReading,/Loading notes/);
assert.doesNotMatch(noReading,/role="tabpanel"|aria-selected="true"|Read [0-2]/);
const tabMarkup = (value,tabs) => renderToStaticMarkup(h(ViewTabs, {value,onValueChange(){}},
  h(ViewTabs.List,{tabs,label:'Open documents',allLabel:'Switch',closeLabel:title=>'Close '+title,onClose(){}}),
  ...tabs.map(({id})=>h(Tabs.Panel,{value:id,key:id},'Reading '+id))
));
const openTabs = tabMarkup('map', [
  {id:'notes', title:'Field notes',icon:Brain},
  {id:'map', title:'Map · west', icon:Brain, display:{name:'Map',detail:'west'},file:{path:'west/Map',pinned:true},description:'Pinned'}
]);
assert.match(openTabs,/role="tablist".*aria-label="Open documents"/);
assert.equal(openTabs.match(/role="tab" aria-selected="true"/g)?.length,1);
assert.match(openTabs,/aria-label="Close Field notes".*data-view-tab="map".*aria-selected="true".*aria-label="Map · west".*aria-description="Pinned"/);
assert.match(openTabs,/role="tabpanel".*Reading map/);
assert.doesNotMatch(openTabs,/Reading notes|data-view-tab-grip/);
assert.match(tabMarkup(null,[]),/<div hidden="".*data-slot="view-tab-strip"/);
const shortNav = currentId=>renderToStaticMarkup(h(NavList,{
  items:[{id:'pier'},{id:'crossing'},{id:'bank'}],initial:1,currentId,moreLabel:'More places',lessLabel:'Fewer places'
}, item=>h(NavRow,{'aria-current':item.id===currentId?'page':undefined},item.id)));
const beyondFirst=shortNav('bank');
assert.match(beyondFirst,/role="list".*pier.*aria-current="page".*bank.*aria-expanded="false".*More places/);
assert.doesNotMatch(beyondFirst,/crossing|Fewer places/);
assert.doesNotMatch(shortNav('pier'),/crossing|bank/);
const navHint = renderToStaticMarkup(h(NavRow,{
  'aria-describedby':'existing',
  preview:{facts:[{value:'East bank'},{value:undefined},{value:'/survey/maps',dir:'ltr'}]}
},'Ferries'));
const descriptionId = navHint.match(/aria-describedby="existing ([^"]+)"/)?.[1];
assert.ok(descriptionId && navHint.includes('id="'+descriptionId+'"'));
assert.match(navHint,/East bank — [/]survey[/]maps/);
const noHint=renderToStaticMarkup(h(NavRow,{preview:{facts:[{}]}},'Empty'));
assert.doesNotMatch(noHint,/aria-describedby/);
const locationName=suffix=>renderToStaticMarkup(h(FolderName,{suffix}));
assert.match(locationName('east/archive/maps/'), /sr-only">east[/]archive[/]maps[/]<.*>maps<.*>east<.*>[/]archive</);
assert.match(locationName('/'), /aria-hidden="true"[^>]*>[/]</);
const navAction = { icon:Brain, label:'New entry', onClick(){} };
const navEntry = h(NavRow, {
  icon:Brain, active:true, 'aria-current':'page',
  toggle:{ label:'Browse entries', controls:'entries', open:false, onToggle(){} },
  action:navAction, note:'05:45', detail:'East bank',
},'First ferry');
const navRow = renderToStaticMarkup(navEntry);
assert.equal(navRow.match(/<button\\b/g)?.length, 3);
assert.match(navRow,/aria-controls="entries"/);
assert.match(navRow,/aria-expanded="false"/);
assert.match(navRow,/aria-label="Browse entries".*<\\/button>.*aria-current="page".*First ferry.*05:45.*East bank.*<\\/button>.*aria-label="New entry"/);
assert.match(renderToStaticMarkup(h(ArrivingText,null,'First ferry')), /First ferry/);
const navGroup = (open, children, action) => renderToStaticMarkup(h(NavGroup, {
  label:'Field notes', open, onOpenChange(){}, count:42, action,
},children));
assert.equal(navGroup(false,[false,null]),'');
const emptyNav = navGroup(true,[],navAction);
assert.match(emptyNav,/New entry/);
assert.doesNotMatch(emptyNav,/Field notes|aria-expanded/);
const closedNav = navGroup(false,navEntry);
assert.match(closedNav,/Field notes.*>42<.*inert="".*First ferry/);
const openNav = navGroup(true,navEntry);
assert.match(openNav,/aria-expanded="true".*Field notes.*First ferry/);
assert.doesNotMatch(openNav,/>42<|inert=/);
const tray = renderToStaticMarkup(h(NoticeTray, {label:'Draft notices'},
  h(NoticeTray.Item,{shown:false},'Obsolete'),
  h(NoticeTray.Item,{status:'pending'},'Waiting'),
  h(NoticeTray.List,{items:[
    {id:'ferry',message:'Ferry',action:{label:'Recover',onClick(){}}},
    {id:'bank',message:'Bank',action:{label:'Remove',icon:Brain,onClick(){}}},
  ]}),
  h(NoticeTray.Row,{shown:true},h('b',null,'Compare'))
));
assert.equal(tray.match(/role="status"/g)?.length, 3);
assert.equal(tray.match(/data-slot="spinner"/g)?.length, 1);
assert.equal(tray.match(/aria-describedby="/g)?.length, 2);
assert.match(tray,/Waiting.*Ferry.*Recover.*Bank.*aria-label="Remove".*Compare/);
assert.doesNotMatch(tray,/Obsolete|role="alert"/);
const sendControls = stop => renderToStaticMarkup(h(DraftActions, {
  send: {label:'Send', descriptionId:'draft-state', dialogIcon:Brain, onClick(){}},
  stop, onFocusExit(){}
}));
assert.match(sendControls(), /aria-haspopup="dialog"/);
const stopping = sendControls({label:'Stopping',isPending:true,onClick(){}});
assert.match(stopping,/aria-busy="true"/);
assert.doesNotMatch(stopping,/aria-haspopup|draft-state|aria-label="Send"/);
const adding = sendControls({label:'Stop',followUp:{label:'Add instructions',shortLabel:'Add'},onClick(){}});
assert.match(adding,/aria-label="Add instructions"/);
assert.match(adding,/aria-describedby="draft-state"/);
assert.match(adding,/>Add<.*aria-label="Stop"/);
assert.doesNotMatch(adding,/aria-haspopup|aria-label="Send"/);
const fileInput = renderToStaticMarkup(h(FileField, {
  placeholder: "Choose file", locale: "en", accept: ".md", onValueChange() {}
}));
assert.match(fileInput, /<button[^>]*tabindex="0"[^>]*>.*Choose file<[/]span>/i);
assert.match(fileInput, /<input[^>]*type="file"[^>]*hidden[^>]*accept=".md"/);
const importFile = props => renderToStaticMarkup(h(ImportField, {
  label:'Workbook', hint:'XLSX', accept:'.xlsx', locale:'en', onValueChange(){},
  labels:{choose:'Pick one', remove:'Remove file',drop:'Drop here',unavailable:'Unavailable',single:'One only',unsupported:'Unsupported'},
  ...props
}));
assert.match(importFile(), /Workbook.*data-slot="file-drop".*Pick one.*accept=".xlsx".*XLSX/);
const failedImport = importFile({value:new File([], 'Empty.xlsx'),error:'Empty file'});
assert.match(failedImport, /aria-invalid="true".*Empty.xlsx.*aria-label="Remove file".*role="alert".*Empty file/);
assert.doesNotMatch(failedImport,/XLSX|Drop here|Unsupported|Pick one/);
assert.match(importFile({disabled:true}), /<button[^>]*disabled/);
function DropArea() {
  const target = useFileDrop({label:'Drop here', icon:Brain, onFiles() {}});
  return h(FileDrop, target, h(Button, null, 'Choose file'));
}
const dropArea = renderToStaticMarkup(h(DropArea));
assert.match(dropArea,/data-slot="file-drop".*Choose file/);
assert.doesNotMatch(dropArea,/role="status"|Drop here/);
const receiving = renderToStaticMarkup(h(FileDrop, {
  drop:{label:'Drop here', icon:Brain}
}, h(Button,null,'Choose file')));
assert.match(receiving, /data-slot="file-drop-cue".*role="status".*Drop here.*Choose file/);
const draftBox = props => renderToStaticMarkup(h(DraftBox, props,
  h(DraftBox.Input,{label:'Message', value:'First line', onValueChange(){},'aria-describedby':'reason'})
));
const writing = draftBox({before:'Attachment',status:{id:'reason',message:'Offline'},controls:'Tools',actions:'Send'});
assert.match(writing, /Attachment.*<textarea.*aria-describedby="reason".*aria-label="Message".*First line.*id="reason".*role="status".*Offline.*Tools.*Send/);
assert.doesNotMatch(draftBox({}), /composer-footer|file-drop-cue|role="status"/);
const fetchingDraft = draftBox({loadingLabel:'Loading draft',actions:'Send',before:'Attachment'});
assert.match(fetchingDraft,/Attachment.*role="status".*Loading draft.*Send/);
assert.doesNotMatch(fetchingDraft, /textarea|First line/);
assert.match(draftBox({drop:{label:'Images only',icon:Brain,refused:true}}),/file-drop-cue.*role="status".*Images only.*First line/);
const addressMarkup = props => renderToStaticMarkup(h(AddressBar, {
  label:'Page address',placeholder:'Enter a URL', value:'example.org', submitLabel:'Open',
  onValueChange(){},onSubmit(){},...props,
}));
const openingPage = addressMarkup({isPending:true,alternate:{
  menuLabel:'More ways to open',label:'Preview',detail:'Original format',onSelect(){}
}});
assert.match(openingPage,/inputMode="url"/i);
assert.match(openingPage,/readonly/i);
assert.ok(openingPage.includes('More ways to open') && openingPage.includes('aria-busy="true"'));
const historyControls = {
  title:'Reader', back:{label:'Back'}, forward:{label:'Next',onClick(){}},
  reload:{label:'Reload',onClick(){}}, close:{label:'Close page',onClick(){}}, tools:'Page tools',
};
const readingPage = addressMarkup({controls:historyControls});
assert.ok(readingPage.includes('aria-label="Back"') && readingPage.includes('aria-label="Next"'));
assert.ok(readingPage.includes('aria-label="Reload"') && readingPage.includes('Page tools'));
const loadingPage = addressMarkup({isPending:true,controls:{
  ...historyControls, stop:{label:'Stop loading',onClick(){}}
}});
assert.doesNotMatch(loadingPage,/readonly/i);
assert.ok(loadingPage.includes('Stop loading') && !loadingPage.includes('aria-label="Reload"'));
const ratingsProps = {label:'How useful', options:[
  {value:'up',label:'Helpful',icon:ThumbsUp},
  {value:'down',label:'Not helpful',icon:ThumbsDown}
],value:'up'};
const showRating = overrides => renderToStaticMarkup(h(RatingBar, {
  ...ratingsProps, onRate(){},comment:{label:'Review note',onOpen(){}}, ...overrides,
}));
const waitingRating = showRating({pendingValue:'down'});
assert.ok(waitingRating.includes('aria-label="Review note"') && waitingRating.includes('aria-haspopup="dialog"'));
assert.ok(waitingRating.includes('aria-busy="true"'));
assert.equal(waitingRating.match(/aria-pressed="true"/g)?.length,1);
assert.equal(showRating({value:undefined,loading:true}).match(/aria-busy="true"/g)?.length,2);
const ratingFields = props => renderToStaticMarkup(h(RatingEditor, {
  ...ratingsProps, commentLabel:'Note',comment:'Useful sample',onValueChange(){},onCommentChange(){},...props,
}));
assert.ok(ratingFields({}).includes('Not helpful') && ratingFields({}).includes('Useful sample'));
const lockedRating = ratingFields({readOnly:true});
assert.ok(!lockedRating.includes('Not helpful') && lockedRating.includes('Helpful'));
assert.match(lockedRating, /<textarea[^>]*readonly/i);
assert.ok(!ratingFields({readOnly:true,comment:''}).includes('<textarea'));
const insert = renderToStaticMarkup(h(InsertMenu, {
  label: 'Insert',
  files: {label: 'Attach images', icon: Brain, accept: 'image/*', multiple: true, onFiles() {}}
}, h(InsertMenu.Item, {label: 'Mention', icon: Brain, shortcut: '@', capture: () => null})));
const filePicker = insert.match(/<input[^>]*type="file"[^>]*>/)[0];
assert.match(filePicker, /hidden/);
assert.match(filePicker, /aria-label="Attach images"/);
assert.ok(filePicker.includes('accept="image/*"'));
assert.match(filePicker, /multiple/);
assert.match(insert, /aria-label="Insert"/);
assert.match(insert, /aria-haspopup="menu"/);
assert.doesNotMatch(insert, /Mention/);
const working = renderToStaticMarkup(h(ActivityLine, {icon:Brain,active:true,label:'Reading notes', detail:{kind:'path',value:'journal/may.md'}}));
assert.match(working, /Reading notes/);
assert.match(working, /may.md/);
assert.doesNotMatch(working, /<button|aria-expanded=/);
const activity = h(ActivityLine, {icon:Brain,label:'Read file',detail:{kind:'path',value:'journal/may.md'}}, 'The ferry was late');
const fold = state => renderToStaticMarkup(h(ActivityFold,{label:'Worked for 2m',open:false,onOpenChange(){},...state},activity));
assert.match(fold(), /aria-expanded="false".*Worked for 2m/);
assert.doesNotMatch(fold(), /Read file/);
assert.match(fold({searchable:true}), /Read file/);
assert.match(fold({reveal:true}), /aria-expanded="true".*Read file/);
assert.equal(fold({open:true,label:undefined}).match(/<button /g)?.length, 1);
const activityLink = renderToStaticMarkup(h(ActivityLink,{icon: Brain,label:'Task',name:'Field notes',current:true,onOpen(){},actions:h(Button,null,'Stop')}));
assert.match(activityLink,/aria-current="true"/);
assert.match(activityLink,/Field notes.*<\\/button>.*<button.*Stop/);
assert.doesNotMatch(activityLink,/aria-expanded=/);
assert.match(renderToStaticMarkup(h(ActivityText,{value:{kind:'machine',value:'wc -l may.md'}})), /wc -l may.md/);
const note = renderToStaticMarkup(h(ReadingBlock, { label: 'Journal' }, 'Met at the ferry'));
assert.match(note, /<p data-copyable=""[^>]*>Met at the ferry<\\/p>/);
assert.doesNotMatch(note, /role="region"|aria-label="Journal"|tab[Ii]ndex="0"/);
const result = renderToStaticMarkup(h(ReadingBlock, { label: 'Result', focusMode: 'always' }, h('strong', null, 'On time')));
assert.match(result, /role="region"/);
assert.match(result, /aria-label="Result"/);
assert.match(result, /tab[Ii]ndex="0"/);
assert.match(result, /<strong>On time<\\/strong>/);
assert.doesNotMatch(result, /<p /);
const inline = renderToStaticMarkup(h(ScrollRegion, { as:'span', label: 'Timetable', focusMode: 'overflow' }, '12:40'));
assert.match(inline, /^<span /);
assert.doesNotMatch(inline, /role="region"|aria-label|tab[Ii]ndex/);
const report = renderToStaticMarkup(h(ScrollFrame, {contentElement: h('table')},
  h('tbody', null, h('tr', null, h('td', null, 'Cycle distance')))));
assert.match(report, /<table\\b[^>]*>/);
assert.doesNotMatch(report, /<table\\b[^>]*role="presentation"/);
assert.match(report, /Cycle distance/);
console.log(renderToStaticMarkup(h(Select, {'aria-label': 'Choose provider for review.role', placeholder: 'Choose provider', value: null, options: [{value: 'review', label: 'Review'}], onValueChange() {}})));
console.log(renderToStaticMarkup(h(FontScaleProvider, {fontSize: 18},
  h(Button, null, 'Review'),
  h(DiffStat, {added: 18, removed: 6}),
  h(Button, {isIconOnly: true, variant: 'ghost', 'aria-label': 'Memory'}, h(Icon, {glyph: Brain, size: 'md'})),
  h(ToggleButtonGroup, {value: ['list'], disallowEmptySelection: true, 'aria-label': 'View mode'}, h(ToggleButton, {value: 'list'}, 'List'), h(ToggleButton, {value: 'grid'}, 'Grid')),
  h(Switch, {'aria-label': 'Enable memory', checked: true, onCheckedChange() {}}),
  h(Checkbox, {'aria-label': 'Select evidence-receipt-7f3c9a1e', checked: true, onCheckedChange() {}}),
  h(Slider, {'aria-label': 'Contrast', value: 40, onValueChange() {}}),
  h(Visibility),
  h(ContentVisibility, {visible: false}, h(ContentVisibility, {visible: true}, h(Visibility))))));
`,
    );
    const html = execFileSync(process.execPath, ["consumer.mjs"], {
      cwd: dir,
      encoding: "utf8",
      env: { ...process.env, NODE_ENV: "production" },
    });
    assert.match(html, /Review/);
    assert.match(html, /View image: Captured page/);
    assert.match(html, /Expanded captured page/);
    assert.match(html, /captured-page\.png/);
    assert.match(html, /宿主说明/);
    assert.match(html, /Written with <strong>emphasis<\/strong>/);
    assert.match(html, /Open details/);
    assert.match(html, /data-record-id="work\/production\/current\/index\.ts"/);
    assert.match(html, />production\/current<\/bdi>/);
    assert.match(html, />docs<\/bdi>/);
    assert.match(html, /<bdi dir="ltr">docs\/earlier\.md<\/bdi>/);
    assert.match(html, /Review coverage/);
    assert.match(html, /aria-valuenow="3"/);
    assert.match(html, /aria-valuemax="4"/);
    assert.match(html, />75%</);
    assert.match(html, />\+18</);
    assert.match(html, />−6</);
    assert.match(html, /aria-label="View mode"/);
    assert.match(html, /<button\b(?=[^>]*aria-pressed="true")[^>]*>List</);
    assert.match(html, /aria-label="Choose provider for review\.role"/);
    assert.match(html, />Choose provider</);
    assert.doesNotMatch(html, />Choose provider for review\.role</);
    assert.match(html, /aria-label="Enable memory"/);
    assert.match(
      html,
      /role="checkbox"[^>]*aria-label="Select evidence-receipt-7f3c9a1e"|aria-label="Select evidence-receipt-7f3c9a1e"[^>]*role="checkbox"/,
    );
    assert.doesNotMatch(html, />[^<]*evidence-receipt-7f3c9a1e/);
    assert.match(html, /aria-label="Contrast"/);
    assert.match(html, /aria-label="Memory"/);
    assert.match(html, /content-visible.*content-hidden/);
    const reloadButton = [
      ...html.matchAll(/<button\b([^>]*)>(.*?)<\/button>/gs),
    ].find(
      ([, , content]) => content.replace(/<[^>]+>/g, "") === "Reload window",
    )?.[1];
    assert.ok(reloadButton);
    assert.match(reloadButton, /\baria-disabled="true"/);
    assert.match(reloadButton, /\baria-busy="true"/);
    assert.doesNotMatch(reloadButton, /\sdisabled(?:[=\s]|$)/);
    assert.match(html, /width="20"/);
    assert.match(html, /class="x/);
    const css = await readFile(
      path.join(dir, "node_modules/@flame/ui/dist/styles.css"),
      "utf8",
    );
    assert.match(css, /--accent/);
    assert.match(css, /:focus-visible/);
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
});
