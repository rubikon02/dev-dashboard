import { useEffect, useState } from "react";
import * as Dialog from "@radix-ui/react-dialog";
import { Archive, ExternalLink, Lock, Plus, Sparkles, Tag, X } from "lucide-react";
import { UpdateGitHubRepo } from "../../wailsjs/go/main/App";
import { types } from "../../wailsjs/go/models";
import {
  buildSuggestedDescriptionClient,
  buildSuggestedTopicsClient,
  CATEGORY_COLOR_CLASSES,
  getCategories,
  normalizeRemoteKeyClient,
  sanitizeTopicClient,
  SEMESTERS,
} from "../lib/categories";
import { cn } from "../lib/utils";
import { Button, Checkbox, Input, Switch } from "./ui/primitives";

export interface GitHubRepoEditorTarget {
  fullName: string;
  name: string;
  url: string;
  localPath?: string;
  description: string;
  homepageUrl: string;
  topics: string[];
  hasIssues: boolean;
  hasProjects: boolean;
  hasWiki: boolean;
  hasDiscussions: boolean;
  isPrivate: boolean;
  isArchived: boolean;
  primaryLanguage?: string;
  stacks?: string[];
  category?: string;
  semester?: number;
  subject?: string;
  sidebarCleaned?: boolean;
}

interface GitHubRepoEditorModalProps {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  target: GitHubRepoEditorTarget | null;
  config: types.AppConfig | null;
  onSaveOrganization: (projectPath: string, remoteKey: string, meta: types.ProjectMetadata) => Promise<void>;
  onSaved: () => void;
  onOpenURL: (url: string) => void;
  onNotify: (msg: string, tone?: "info" | "success" | "error") => void;
}

export function GitHubRepoEditorModal({
  open,
  onOpenChange,
  target,
  config,
  onSaveOrganization,
  onSaved,
  onOpenURL,
  onNotify,
}: GitHubRepoEditorModalProps) {
  const [category, setCategory] = useState("");
  const [semester, setSemester] = useState(0);
  const [subject, setSubject] = useState("");
  const [sidebarCleaned, setSidebarCleaned] = useState(false);

  const [description, setDescription] = useState("");
  const [homepageUrl, setHomepageUrl] = useState("");
  const [topics, setTopics] = useState<string[]>([]);
  const [topicDraft, setTopicDraft] = useState("");

  const [hasIssues, setHasIssues] = useState(true);
  const [hasProjects, setHasProjects] = useState(true);
  const [hasWiki, setHasWiki] = useState(true);
  const [hasDiscussions, setHasDiscussions] = useState(false);
  const [isPrivate, setIsPrivate] = useState(true);
  const [isArchived, setIsArchived] = useState(false);

  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open || !target) return;
    setCategory(target.category || "");
    setSemester(target.semester || 0);
    setSubject(target.subject || "");
    setSidebarCleaned(Boolean(target.sidebarCleaned));
    setDescription(target.description || "");
    setHomepageUrl(target.homepageUrl || "");
    setTopics([...(target.topics || [])]);
    setTopicDraft("");
    setHasIssues(target.hasIssues);
    setHasProjects(target.hasProjects);
    setHasWiki(target.hasWiki);
    setHasDiscussions(target.hasDiscussions);
    setIsPrivate(target.isPrivate);
    setIsArchived(target.isArchived);
    setError("");
  }, [open, target]);

  if (!target) return null;

  const categories = getCategories(config);
  const uniLabel = config?.universityLabel || "";
  const uniTag = config?.universityTag || "studies";

  const suggestedTopics = buildSuggestedTopicsClient(
    category,
    semester,
    target.stacks || [],
    target.primaryLanguage || "",
    uniTag
  ).filter((t) => !topics.includes(t));

  const addTopic = (raw: string) => {
    const clean = sanitizeTopicClient(raw);
    if (!clean || topics.includes(clean) || topics.length >= 20) return;
    setTopics((prev) => [...prev, clean]);
    setTopicDraft("");
  };

  const handleAutoFill = () => {
    if (category === "studies") {
      const sd = buildSuggestedDescriptionClient(category, semester, subject, uniLabel);
      if (sd) setDescription(sd);
    }
    const nextTopics = buildSuggestedTopicsClient(
      category,
      semester,
      target.stacks || [],
      target.primaryLanguage || "",
      uniTag
    );
    const merged = Array.from(new Set([...topics, ...nextTopics])).slice(0, 20);
    setTopics(merged);
  };

  const handleSave = async () => {
    setSaving(true);
    setError("");
    try {
      const meta = types.ProjectMetadata.createFrom({
        category,
        semester: category === "studies" ? semester : 0,
        subject: category === "studies" ? subject.trim() : "",
        sidebarCleaned,
      });
      await onSaveOrganization(
        target.localPath || "",
        normalizeRemoteKeyClient(target.fullName),
        meta
      );

      const upd = types.GitHubRepoUpdate.createFrom({
        fullName: target.fullName,
        description: description.trim(),
        homepageUrl: homepageUrl.trim(),
        topics,
        updateTopics: true,
        hasIssues,
        hasProjects,
        hasWiki,
        hasDiscussions,
        isPrivate: isPrivate !== target.isPrivate ? isPrivate : undefined,
        isArchived: isArchived !== target.isArchived ? isArchived : undefined,
      });
      await UpdateGitHubRepo(upd);
      onNotify(`Updated ${target.fullName}`, "success");
      onSaved();
      onOpenChange(false);
    } catch (err) {
      setError(String(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/55 backdrop-blur-[2px]" />
        <Dialog.Content className="fixed left-1/2 top-1/2 z-50 w-full max-w-2xl max-h-[88vh] -translate-x-1/2 -translate-y-1/2 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-surface)] shadow-2xl flex flex-col outline-none">
          <div className="px-5 py-3.5 border-b border-[var(--border-subtle)] flex items-center justify-between gap-2">
            <div className="min-w-0">
              <Dialog.Title className="text-sm font-semibold truncate">
                Edit GitHub Metadata — {target.fullName}
              </Dialog.Title>
              <p className="text-[11px] text-[var(--text-muted)]">
                Syncs About, Topics, and tab toggles directly to GitHub + saves local category
              </p>
            </div>
            <Button variant="ghost" size="icon" onClick={() => onOpenChange(false)}>
              <X className="h-4 w-4" />
            </Button>
          </div>

          <div className="flex-1 overflow-y-auto p-5 space-y-4 text-xs">
            {error && (
              <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-2.5 text-rose-400">
                {error}
              </div>
            )}

            {/* Category & Studies metadata */}
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-3.5 space-y-3">
              <div className="flex items-center justify-between gap-2">
                <span className="font-semibold">Category</span>
                <Button size="sm" variant="outline" onClick={handleAutoFill}>
                  <Sparkles className="h-3 w-3 text-sky-500" />
                  Fill About & Topics
                </Button>
              </div>
              <div className="flex flex-wrap gap-1.5">
                {categories.map((c) => {
                  const active = category === c.id;
                  return (
                    <button
                      key={c.id}
                      type="button"
                      onClick={() => setCategory(active ? "" : c.id)}
                      className={cn(
                        "rounded-md border px-2.5 py-1 text-[11px] font-medium cursor-pointer transition-colors",
                        active
                          ? CATEGORY_COLOR_CLASSES[c.color] || CATEGORY_COLOR_CLASSES.neutral
                          : "border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                      )}
                    >
                      {c.label}
                    </button>
                  );
                })}
              </div>

              {category === "studies" && (
                <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5 pt-1">
                  <div className="space-y-1">
                    <label className="text-[11px] text-[var(--text-muted)]">Semester</label>
                    <select
                      value={semester}
                      onChange={(e) => setSemester(Number(e.target.value))}
                      className="h-8 w-full rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 text-xs"
                    >
                      <option value={0}>— Select —</option>
                      {SEMESTERS.map((s) => (
                        <option key={s} value={s}>
                          {uniLabel} Semestr {s}
                        </option>
                      ))}
                    </select>
                  </div>
                  <div className="sm:col-span-2 space-y-1">
                    <label className="text-[11px] text-[var(--text-muted)]">Subject / Course Name</label>
                    <Input
                      value={subject}
                      onChange={(e) => setSubject(e.target.value)}
                      placeholder="e.g. Multimedialne i responsywne strony WWW"
                    />
                  </div>
                </div>
              )}
            </div>

            {/* Description & Homepage */}
            <div className="grid grid-cols-1 gap-3">
              <div className="space-y-1">
                <label className="font-semibold">About Description</label>
                <Input
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  placeholder="Short repository description shown in GitHub About sidebar"
                />
              </div>
              <div className="space-y-1">
                <label className="font-semibold">Homepage URL (optional)</label>
                <Input
                  value={homepageUrl}
                  onChange={(e) => setHomepageUrl(e.target.value)}
                  placeholder="https://..."
                />
              </div>
            </div>

            {/* Topics */}
            <div className="space-y-2">
              <label className="font-semibold flex items-center gap-1.5">
                <Tag className="h-3.5 w-3.5 text-sky-500" />
                Topics ({topics.length}/20)
              </label>
              <div className="flex flex-wrap gap-1.5 min-h-[28px]">
                {topics.map((t) => (
                  <span
                    key={t}
                    className="inline-flex items-center gap-1 rounded-md border border-sky-500/30 bg-sky-500/12 px-2 py-0.5 text-[11px] text-sky-600 dark:text-sky-300"
                  >
                    {t}
                    <button
                      type="button"
                      onClick={() => setTopics((prev) => prev.filter((x) => x !== t))}
                      className="hover:text-rose-400 cursor-pointer"
                    >
                      <X className="h-3 w-3" />
                    </button>
                  </span>
                ))}
              </div>
              <div className="flex gap-2">
                <Input
                  value={topicDraft}
                  onChange={(e) => setTopicDraft(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" || e.key === ",") {
                      e.preventDefault();
                      addTopic(topicDraft);
                    }
                  }}
                  placeholder="Add topic and press Enter..."
                />
                <Button size="sm" onClick={() => addTopic(topicDraft)}>
                  <Plus className="h-3.5 w-3.5" /> Add
                </Button>
              </div>
              {suggestedTopics.length > 0 && (
                <div className="flex items-center flex-wrap gap-1.5 pt-0.5">
                  <span className="text-[10px] text-[var(--text-muted)]">Suggestions:</span>
                  {suggestedTopics.map((st) => (
                    <button
                      key={st}
                      type="button"
                      onClick={() => addTopic(st)}
                      className="rounded border border-dashed border-[var(--border-strong)] px-1.5 py-0.5 text-[10px] text-[var(--text-secondary)] hover:border-sky-500 hover:text-sky-500 cursor-pointer"
                    >
                      + {st}
                    </button>
                  ))}
                </div>
              )}
            </div>

            {/* Repository Tabs & Visibility */}
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-3.5 space-y-2.5">
              <div className="font-semibold">Repository Sections & State</div>
              <div className="grid grid-cols-2 gap-3">
                <div className="flex items-center justify-between gap-2">
                  <span>Issues tab</span>
                  <Switch checked={hasIssues} onCheckedChange={setHasIssues} />
                </div>
                <div className="flex items-center justify-between gap-2">
                  <span>Wiki tab</span>
                  <Switch checked={hasWiki} onCheckedChange={setHasWiki} />
                </div>
                <div className="flex items-center justify-between gap-2">
                  <span>Projects tab</span>
                  <Switch checked={hasProjects} onCheckedChange={setHasProjects} />
                </div>
                <div className="flex items-center justify-between gap-2">
                  <span>Discussions</span>
                  <Switch checked={hasDiscussions} onCheckedChange={setHasDiscussions} />
                </div>
                <div className="flex items-center justify-between gap-2">
                  <span className="inline-flex items-center gap-1">
                    <Lock className="h-3 w-3 text-amber-500" /> Private
                  </span>
                  <Switch checked={isPrivate} onCheckedChange={setIsPrivate} />
                </div>
                <div className="flex items-center justify-between gap-2">
                  <span className="inline-flex items-center gap-1">
                    <Archive className="h-3 w-3 text-[var(--text-muted)]" /> Archived
                  </span>
                  <Switch checked={isArchived} onCheckedChange={setIsArchived} />
                </div>
              </div>
              {isPrivate !== target.isPrivate && (
                <p className="text-[11px] text-amber-500">
                  Changing visibility may affect stars/watchers or fork networks on GitHub.
                </p>
              )}
              {isArchived && !target.isArchived && (
                <p className="text-[11px] text-amber-500">
                  Archiving makes the repository read-only on GitHub (reversible anytime).
                </p>
              )}
            </div>

            {/* Manual GitHub Sidebar Checklist */}
            <div className="rounded-xl border border-amber-500/25 bg-amber-500/5 p-3.5 flex flex-wrap items-center justify-between gap-3">
              <div className="space-y-1 flex-1 min-w-[200px]">
                <label className="flex items-center gap-2 font-medium cursor-pointer">
                  <Checkbox checked={sidebarCleaned} onCheckedChange={setSidebarCleaned} />
                  <span>Sidebar cleaned (Releases / Packages / Environments)</span>
                </label>
                <p className="text-[10px] text-[var(--text-muted)] pl-6">
                  GitHub does not expose an API for the 3 "Include in the home page" checkboxes in the About gear menu — mark this after hiding them manually.
                </p>
              </div>
              {target.url && (
                <Button size="sm" variant="outline" onClick={() => onOpenURL(target.url)}>
                  <ExternalLink className="h-3 w-3" /> Open Repo
                </Button>
              )}
            </div>
          </div>

          <div className="px-5 py-3 border-t border-[var(--border-subtle)] flex justify-end gap-2">
            <Button variant="ghost" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button variant="primary" disabled={saving} onClick={handleSave}>
              {saving ? "Saving to GitHub..." : "Save Changes"}
            </Button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
