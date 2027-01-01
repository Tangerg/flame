import { Notice } from "@flame/ui";
import { color, font, fontSize, space } from "@flame/ui/tokens.stylex";
import * as stylex from "@stylexjs/stylex";
import { type ErrorInfo, type ReactNode, Component } from "react";
import { Trans, useT } from "@/lib/i18n/index";
import { FailureDetails } from "@/ui/atoms/index";
import { failureDiagnostics } from "@/lib/diagnostics";
import { reportPluginError } from "@/extensions/errors";

const styles = stylex.create({
  failure: { display: "flex", flexDirection: "column", gap: space.s1 },
  reason: { color: color.muted, fontFamily: font.mono, fontSize: fontSize.code },
});

interface Props {
  plugin: string;
  label?: string;
  children: ReactNode;
  fallback?: ReactNode;
}

interface State {
  error: Error | null;
}

export class PluginBoundary extends Component<Props, State> {
  override state: State = { error: null };

  static getDerivedStateFromError(error: Error): State {
    return { error };
  }

  override componentDidCatch(error: Error, info: ErrorInfo): void {
    console.error(`[plugin] ${this.props.plugin} render failed:`, error, info.componentStack);
    reportPluginError(this.props.plugin, "render", error, info.componentStack ?? undefined);
  }

  override render(): ReactNode {
    if (!this.state.error) return this.props.children;
    return (
      <>
        <PluginFailure
          plugin={this.props.plugin}
          label={this.props.label ?? this.props.plugin}
          error={this.state.error}
          onRetry={() => this.setState({ error: null })}
        />
        {this.props.fallback}
      </>
    );
  }
}

function PluginFailure({
  plugin,
  label,
  error,
  onRetry,
}: {
  plugin: string;
  label: string;
  error: Error;
  onRetry: () => void;
}) {
  const t = useT();
  return (
    <Notice status="danger" action={{ label: t("common.retry"), onClick: onRetry }}>
      <div {...stylex.props(styles.failure)}>
        <Trans
          i18nKey="plugins.renderFailed"
          values={{ plugin: label }}
          components={{ strong: <strong /> }}
        />
        <code {...stylex.props(styles.reason)}>{error.message}</code>
        <FailureDetails diagnostics={failureDiagnostics(`plugin ${plugin}`, error)} />
      </div>
    </Notice>
  );
}
