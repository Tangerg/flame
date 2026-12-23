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
import { Alert, Button, Callout, CalloutLabelsProvider, Checkbox, ContentVisibility, DiffFileList, DiffStat, EvidenceImage, FontScaleProvider, Icon, ImageViewport, Label, ListBox, Popover, ProgressBar, ScrollFrame, Select, Slider, Switch, ToggleButton, ToggleButtonGroup, useContentVisible } from '@flame/ui';
import { Brain } from '@flame/icons/react';
import { providerDisplayName } from '@flame/ui/provider-labels';
import assert from 'node:assert/strict';
const h = createElement;
assert.equal(providerDisplayName('AZUREOPENAI'), 'Azure OpenAI');
assert.equal(providerDisplayName('openai-compatible'), 'OpenAI-compatible');
assert.equal(providerDisplayName('local-gateway'), 'Local-gateway');
function Visibility() { return h('output', null, useContentVisible() ? 'content-visible' : 'content-hidden'); }
const imageLabels = {fit: 'Fit image', view: 'View image', close: 'Close image preview', description: 'Image description', zoomIn: 'Zoom in image', zoomOut: 'Zoom out image'};
console.log(renderToStaticMarkup(h(EvidenceImage, {src: 'captured-page.png', alt: 'Captured page', labels: imageLabels})));
console.log(renderToStaticMarkup(h(ImageViewport, {image: {src: 'captured-page.png', alt: 'Captured page'}, label: 'Expanded captured page', labels: imageLabels})));
console.log(renderToStaticMarkup(h(CalloutLabelsProvider, {labels: {note: '宿主说明', tip: 'Host tip', important: 'Host important', warning: 'Host warning', caution: 'Host caution'}}, h(Callout, {kind: 'note'}, 'Independent Callout body'))));
console.log(renderToStaticMarkup(h(ProgressBar, {value: 3, max: 4, locale: 'en'}, h(Label, null, 'Review coverage'), h(ProgressBar.Output), h(ProgressBar.Track, null, h(ProgressBar.Fill)))));
console.log(renderToStaticMarkup(h(Popover, null, h(Popover.Trigger, null, 'Open details'), h(Popover.Content, {'aria-label': 'Portable details'}, 'Captured detail'))));
console.log(renderToStaticMarkup(h(Alert, {status: 'warning'}, h(Alert.Indicator), h(Alert.Content, null, h(Alert.Title, null, 'Reload required')), h(Button, {size: 'sm', isPending: true}, 'Reload window'))));
const currentFile = 'work/production/current/index.ts';
const allPaths = [currentFile, 'work/review/current/index.ts', 'README.md', 'docs/later.md', 'work/docs/later.md'];
const files = [
  {path: currentFile, added: 2, removed: 1},
  {path: 'README.md', added: 1, removed: 0},
  {path: 'docs/later.md', status: 'Renamed', added: 0, removed: 0, previous: {path: 'docs/earlier.md', label: 'Renamed from'}},
];
console.log(renderToStaticMarkup(h(DiffFileList, {files, allPaths, rootLabel: 'Workspace root', label: 'Changed files', onSelect() {}})));
const report = renderToStaticMarkup(h(ScrollFrame, {contentElement: h('table')},
  h('tbody', null, h('tr', null, h('td', null, 'Cycle distance')))));
assert.match(report, /<table\\b[^>]*>/);
assert.doesNotMatch(report, /<table\\b[^>]*role="presentation"/);
assert.match(report, /Cycle distance/);
const items = [{value: 'review', label: 'Review'}];
const select = (props, placeholder) => h(Select, {value: null, items, onValueChange() {}}, h(Select.Trigger, props, h(Select.Value, {placeholder}), h(Select.Indicator)), h(Select.Popover, null, h(ListBox, null, (item) => h(ListBox.Item, {id: item.value, textValue: item.label}, item.label))));
console.log(renderToStaticMarkup(select({'aria-label': 'Choose provider for review.role'}, 'Choose provider')));
console.log(renderToStaticMarkup(h(FontScaleProvider, {fontSize: 18},
  h(Button, null, 'Review'),
  h(DiffStat, {added: 18, removed: 6}),
  h(Button, {isIconOnly: true, variant: 'ghost', 'aria-label': 'Memory'}, h(Icon, {glyph: Brain, size: 'md'})),
  h(ToggleButtonGroup, {value: ['list'], disallowEmptySelection: true, 'aria-label': 'View mode'}, h(ToggleButton, {value: 'list'}, 'List'), h(ToggleButton, {value: 'grid'}, 'Grid')),
  h(Switch, {checked: true, onCheckedChange() {}}, h(Switch.Content, {'aria-label': 'Enable memory'}, h(Switch.Control, null, h(Switch.Thumb)))),
  h(Checkbox, {checked: true, onCheckedChange() {}}, h(Checkbox.Content, {'aria-label': 'Select evidence-receipt-7f3c9a1e'}, h(Checkbox.Control, null, h(Checkbox.Indicator)))),
  h(Slider, {value: 40, onValueChange() {}}, h(Slider.Track, null, h(Slider.Fill), h(Slider.Thumb, {'aria-label': 'Contrast'}))),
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
    assert.match(html, /Independent Callout body/);
    assert.match(html, /Open details/);
    assert.match(html, /data-diff-file="work\/production\/current\/index\.ts"/);
    assert.match(html, />production\/current<\/span>/);
    assert.match(html, />Workspace root<\/span>/);
    assert.match(html, />docs<\/span>/);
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
