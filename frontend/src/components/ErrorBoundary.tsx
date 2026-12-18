import * as React from "react";
import { AlertTriangle, RotateCcw } from "lucide-react";

interface ErrorBoundaryState {
  error: Error | null;
}

export class ErrorBoundary extends React.Component<
  { children: React.ReactNode },
  ErrorBoundaryState
> {
  constructor(props: { children: React.ReactNode }) {
    super(props);
    this.state = { error: null };
  }

  static getDerivedStateFromError(error: Error): ErrorBoundaryState {
    return { error };
  }

  render() {
    if (this.state.error) {
      return (
        <div className="h-screen w-screen flex items-center justify-center bg-[var(--bg-canvas)] text-[var(--text-primary)] p-6">
          <div className="max-w-lg w-full rounded-xl border border-rose-500/40 bg-[var(--bg-surface)] p-6 space-y-4 shadow-xl">
            <div className="flex items-center gap-2.5 text-rose-500">
              <AlertTriangle className="h-5 w-5 shrink-0" />
              <h1 className="text-sm font-semibold">Unexpected UI Error</h1>
            </div>
            <pre className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-3 text-xs font-mono text-rose-300 whitespace-pre-wrap overflow-auto max-h-48">
              {this.state.error.message}
            </pre>
            <div className="flex justify-end gap-2">
              <button
                onClick={() => this.setState({ error: null })}
                className="inline-flex items-center gap-1.5 rounded-md border border-[var(--border-strong)] px-3 py-1.5 text-xs font-medium hover:bg-[var(--bg-elevated)] cursor-pointer"
              >
                Recover
              </button>
              <button
                onClick={() => window.location.reload()}
                className="inline-flex items-center gap-1.5 rounded-md bg-sky-600 hover:bg-sky-500 text-white px-3 py-1.5 text-xs font-medium cursor-pointer"
              >
                <RotateCcw className="h-3.5 w-3.5" /> Reload App
              </button>
            </div>
          </div>
        </div>
      );
    }
    return this.props.children;
  }
}
