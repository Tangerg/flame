import { iconGlyph } from "@/ui/icons/index";
import { AgentAppShell } from "@/ui/agent/index";
import { AgentComposerSurface } from "@/ui/agent/index";
import { AgentContentCard } from "@/ui/agent/index";
import { AgentRow } from "@/ui/agent/index";
import { AgentStatusPill } from "@/ui/agent/index";
import { AgentSurfaceHeader } from "@/ui/agent/index";
import { Button, Tooltip, Icon } from "@flame/ui";
import * as stylex from "@stylexjs/stylex";
import { fx } from "./fixtureStyles";
import { type as typeStep } from "@flame/ui/tokens.stylex";
interface VisualFoundationFixtureProps {
  sidebarOpen: boolean;
}

const SESSION_ROWS = [
  { id: "api", title: "Refine runtime protocol", meta: "now", active: true },
  { id: "visual", title: "Polish desktop shell", meta: "12m", active: false },
  { id: "tests", title: "Close conformance gaps", meta: "1h", active: false },
] as const;

function WorkIndexFixture() {
  return (
    <div {...stylex.props(fx.pane)}>
      <AgentSurfaceHeader divider={false}>
        <span {...stylex.props(fx.semibold, fx.ink, typeStep.uiMd)}>Flame</span>
        <span {...stylex.props(fx.minRail)} />
        <Tooltip>
          <Button aria-label="Search" variant="ghost" isIconOnly size="sm">
            <Icon glyph={iconGlyph("search")} size="sm" />
          </Button>
          <Tooltip.Content>Search</Tooltip.Content>
        </Tooltip>
        <Tooltip>
          <Button aria-label="New session" variant="ghost" isIconOnly size="sm">
            <Icon glyph={iconGlyph("edit")} size="sm" />
          </Button>
          <Tooltip.Content>New session</Tooltip.Content>
        </Tooltip>
      </AgentSurfaceHeader>
      <div {...stylex.props(fx.pane, fx.listPad)}>
        <div {...stylex.props(typeStep.uiXs, fx.specimenLabel)}>Work index</div>
        <AgentRow icon="folder" trailing={<span {...stylex.props(fx.figures)}>3</span>}>
          scope
        </AgentRow>
        <div {...stylex.props(fx.columnTight)}>
          {SESSION_ROWS.map((session) => (
            <AgentRow
              key={session.id}
              icon="chat"
              indent="nested"
              active={session.active}
              trailing={
                <span {...stylex.props(typeStep.uiXs, fx.mono, fx.faint, fx.figures)}>
                  {session.meta}
                </span>
              }
            >
              {session.title}
            </AgentRow>
          ))}
        </div>
      </div>
      <div {...stylex.props(fx.captionRow)}>
        <Tooltip>
          <Button aria-label="Settings" variant="ghost" isIconOnly size="sm">
            <Icon glyph={iconGlyph("settings")} size="sm" />
          </Button>
          <Tooltip.Content>Settings</Tooltip.Content>
        </Tooltip>
        <span {...stylex.props(fx.muted, typeStep.uiSm)}>Visual fixture</span>
      </div>
    </div>
  );
}

function ComposerFixture() {
  return (
    <AgentComposerSurface data-testid="composer" {...stylex.props(fx.relative)}>
      <div {...stylex.props(fx.editorBox, typeStep.uiMd)}>
        Ask Flame to inspect, change, or explain this workspace…
      </div>
      <div {...stylex.props(fx.footerBox)}>
        <Button variant="ghost" size="sm">
          Agent
        </Button>
        <Button variant="ghost" size="sm">
          Auto
        </Button>
        <span {...stylex.props(fx.minRail)} />
        <Tooltip>
          <Button aria-label="Send" variant="primary" isIconOnly size="md">
            <Icon glyph={iconGlyph("arrow-up")} size="md" />
          </Button>
          <Tooltip.Content>Send</Tooltip.Content>
        </Tooltip>
      </div>
    </AgentComposerSurface>
  );
}

function FoundationSurface({ sidebarOpen }: { sidebarOpen: boolean }) {
  return (
    <AgentContentCard label="Visual foundation" data-testid="content-card">
      <AgentSurfaceHeader corner="window">
        <Tooltip>
          <Button aria-label="Toggle work index" variant="ghost" isIconOnly size="sm">
            <Icon glyph={iconGlyph("panel-l")} size="sm" />
          </Button>
          <Tooltip.Content>Toggle work index</Tooltip.Content>
        </Tooltip>
        <span {...stylex.props(typeStep.uiSm, fx.mono, fx.faint)}>scope</span>
        <span {...stylex.props(fx.faint, typeStep.uiMd)}>/</span>
        <span {...stylex.props(fx.truncate, fx.semibold, fx.ink, typeStep.uiMd)}>
          Visual foundation
        </span>
        <AgentStatusPill tone="idle">Ready</AgentStatusPill>
        <span {...stylex.props(fx.minRail)} />
        <Tooltip>
          <Button aria-label="Open context dock" variant="ghost" isIconOnly size="sm">
            <Icon glyph={iconGlyph("panel-r")} size="sm" />
          </Button>
          <Tooltip.Content>Open context dock</Tooltip.Content>
        </Tooltip>
      </AgentSurfaceHeader>

      <div {...stylex.props(fx.pane)}>
        <div {...stylex.props(fx.measure)}>
          <div {...stylex.props(typeStep.uiXs, fx.specimenLabelFlush)}>
            Deterministic visual fixture
          </div>
          <h1 {...stylex.props(fx.heading, typeStep.displayMd)}>
            One visual language, one source of truth.
          </h1>
          <p {...stylex.props(fx.lede, typeStep.uiMd)}>
            Production primitives, with viewport, locale and appearance held still.
          </p>

          <div {...stylex.props(fx.cardGrid)}>
            <section {...stylex.props(fx.card)}>
              <div {...stylex.props(fx.medium, fx.faint, typeStep.uiSm)}>TYPE LADDER</div>
              <div {...stylex.props(fx.rowBaseline)}>
                <span {...stylex.props(typeStep.ui2xs)}>9</span>
                <span {...stylex.props(typeStep.uiXs)}>10</span>
                <span {...stylex.props(typeStep.uiSm)}>11</span>
                <span {...stylex.props(typeStep.uiMd)}>12</span>
                <span {...stylex.props(typeStep.uiMd)}>13</span>
                <code {...stylex.props(typeStep.code, fx.mono)}>code 11</code>
              </div>
            </section>
            <section {...stylex.props(fx.card)}>
              <div {...stylex.props(fx.medium, fx.faint, typeStep.uiSm)}>SURFACE ROLES</div>
              <div {...stylex.props(fx.row)}>
                <Button variant="primary" size="sm">
                  Continue
                </Button>
                <Button variant="outline" size="sm">
                  Review
                </Button>
                <AgentStatusPill tone="waiting">Needs input</AgentStatusPill>
              </div>
            </section>
          </div>

          <div {...stylex.props(fx.minField)} />
          <ComposerFixture />
          <div {...stylex.props(fx.hairline)} />
        </div>
      </div>
      <output className="sr-only" data-testid="sidebar-state">
        {sidebarOpen ? "expanded" : "collapsed"}
      </output>
    </AgentContentCard>
  );
}

export function VisualFoundationFixture({ sidebarOpen }: VisualFoundationFixtureProps) {
  return (
    <AgentAppShell
      sidebarLabel="Work index"
      sidebarResizeLabel="Resize the work index"
      sidebarOpen={sidebarOpen}
      compactSidebar={false}
      sidebarLayout={null}
      onLayoutChanged={() => undefined}
      onSidebarChange={() => undefined}
      sidebarExpandLabel="Expand the foundation fixture sidebar"
      sidebarCollapseLabel="Collapse the foundation fixture sidebar"
      sidebar={<WorkIndexFixture />}
      main={<FoundationSurface sidebarOpen={sidebarOpen} />}
    />
  );
}
