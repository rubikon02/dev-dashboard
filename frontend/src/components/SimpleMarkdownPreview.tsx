import React from "react";

/**
 * Lightweight, zero-dependency Markdown preview renderer for README drafts.
 * Safely renders headings, bullet lists, links, inline code, fenced code blocks, and paragraphs.
 */
export function SimpleMarkdownPreview({ content }: { content: string }) {
  const lines = (content || "").replace(/\r\n/g, "\n").split("\n");
  const blocks: React.ReactNode[] = [];
  let i = 0;

  while (i < lines.length) {
    const line = lines[i];

    // Fenced code block
    if (line.trim().startsWith("```")) {
      const lang = line.trim().slice(3).trim();
      const codeLines: string[] = [];
      i++;
      while (i < lines.length && !lines[i].trim().startsWith("```")) {
        codeLines.push(lines[i]);
        i++;
      }
      i++; // skip closing fence
      blocks.push(
        <pre
          key={`code-${i}`}
          className="my-2 rounded-lg border border-[var(--border-subtle)] bg-zinc-950 text-zinc-100 p-3 text-[11px] font-mono overflow-x-auto"
        >
          {lang && <div className="text-[9px] uppercase text-zinc-500 mb-1">{lang}</div>}
          <code>{codeLines.join("\n")}</code>
        </pre>
      );
      continue;
    }

    // Blank line
    if (!line.trim()) {
      i++;
      continue;
    }

    // Headings
    const hMatch = line.match(/^(#{1,4})\s+(.*)$/);
    if (hMatch) {
      const lvl = hMatch[1].length;
      const text = hMatch[2];
      const cls =
        lvl === 1
          ? "text-lg font-bold border-b border-[var(--border-subtle)] pb-1.5 mt-2 mb-2"
          : lvl === 2
          ? "text-sm font-semibold border-b border-[var(--border-subtle)] pb-1 mt-4 mb-2"
          : "text-xs font-semibold mt-3 mb-1";
      blocks.push(
        <div key={`h-${i}`} className={cls}>
          {renderInline(text)}
        </div>
      );
      i++;
      continue;
    }

    // Unordered list
    if (/^\s*[-*]\s+/.test(line)) {
      const items: string[] = [];
      while (i < lines.length && /^\s*[-*]\s+/.test(lines[i])) {
        items.push(lines[i].replace(/^\s*[-*]\s+/, ""));
        i++;
      }
      blocks.push(
        <ul key={`ul-${i}`} className="my-2 list-disc pl-5 space-y-1 text-xs">
          {items.map((it, idx) => (
            <li key={idx}>{renderInline(it)}</li>
          ))}
        </ul>
      );
      continue;
    }

    // Ordered list
    if (/^\s*\d+\.\s+/.test(line)) {
      const items: string[] = [];
      while (i < lines.length && /^\s*\d+\.\s+/.test(lines[i])) {
        items.push(lines[i].replace(/^\s*\d+\.\s+/, ""));
        i++;
      }
      blocks.push(
        <ol key={`ol-${i}`} className="my-2 list-decimal pl-5 space-y-1 text-xs">
          {items.map((it, idx) => (
            <li key={idx}>{renderInline(it)}</li>
          ))}
        </ol>
      );
      continue;
    }

    // Paragraph
    const pLines: string[] = [];
    while (
      i < lines.length &&
      lines[i].trim() &&
      !lines[i].trim().startsWith("```") &&
      !/^(#{1,4})\s+/.test(lines[i]) &&
      !/^\s*[-*]\s+/.test(lines[i]) &&
      !/^\s*\d+\.\s+/.test(lines[i])
    ) {
      pLines.push(lines[i]);
      i++;
    }
    blocks.push(
      <p key={`p-${i}`} className="my-1.5 text-xs leading-relaxed text-[var(--text-secondary)]">
        {renderInline(pLines.join(" "))}
      </p>
    );
  }

  return <div className="space-y-0.5 text-[var(--text-primary)]">{blocks}</div>;
}

function renderInline(text: string): React.ReactNode[] {
  const tokens: React.ReactNode[] = [];
  const regex = /(\[([^\]]+)\]\(([^)]+)\)|`([^`]+)`|\*\*([^*]+)\*\*)/g;
  let lastIdx = 0;
  let match: RegExpExecArray | null;
  let key = 0;

  while ((match = regex.exec(text)) !== null) {
    if (match.index > lastIdx) {
      tokens.push(text.slice(lastIdx, match.index));
    }
    if (match[2] && match[3]) {
      tokens.push(
        <span
          key={key++}
          className="text-sky-500 underline decoration-sky-500/40"
          title={match[3]}
        >
          {match[2]}
        </span>
      );
    } else if (match[4]) {
      tokens.push(
        <code
          key={key++}
          className="rounded bg-[var(--bg-elevated)] border border-[var(--border-subtle)] px-1 py-0.5 font-mono text-[10px]"
        >
          {match[4]}
        </code>
      );
    } else if (match[5]) {
      tokens.push(
        <strong key={key++} className="font-semibold text-[var(--text-primary)]">
          {match[5]}
        </strong>
      );
    }
    lastIdx = regex.lastIndex;
  }
  if (lastIdx < text.length) {
    tokens.push(text.slice(lastIdx));
  }
  return tokens;
}
