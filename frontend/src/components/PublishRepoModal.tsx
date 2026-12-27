import { useEffect, useState } from "react";
import * as Dialog from "@radix-ui/react-dialog";
import {
  ChevronDown,
  ChevronRight,
  Loader2,
  Lock,
  Plus,
  Sparkles,
  UploadCloud,
  X,
} from "lucide-react";
import { GenerateProjectReadme } from "../../wailsjs/go/main/App";
import { types } from "../../wailsjs/go/models";
import {
  buildSuggestedDescriptionClient,
  buildSuggestedTopicsClient,
  CATEGORY_COLOR_CLASSES,
  getCategories,
  sanitizeTopicClient,
  SEMESTERS,
} from "../lib/categories";
import { cn } from "../lib/utils";
import { Button, Checkbox, Input } from "./ui/primitives";

interface PublishRepoModalProps {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  project: types.Project | null;
  config: types.AppConfig | null;
  envStatus: types.EnvironmentStatus | null;
  onPublish: (opts: types.PublishRepoOptions) => Promise<types.GitInfo>;
}

export function PublishRepoModal({
  open,
  onOpenChange,
  project,
  config,
  envStatus,
  onPublish,
}: PublishRepoModalProps) {
  const [repoName, setRepoName] = useState("");
  const [isPrivate, setIsPrivate] = useState(true);
  const [category, setCategory] = useState("");
  const [semester, setSemester] = useState(0);
  const [subject, setSubject] = useState("");
  const [description, setDescription] = useState("");
  const [topics, setTopics] = useState<string[]>([]);
  const [topicDraft, setTopicDraft] = useState("");
  const [disableWiki, setDisableWiki] = useState(true);
  const [disableProjects, setDisableProjects] = useState(true);
  const [disableIssues, setDisableIssues] = useState(false);
  const [generateGitignore, setGenerateGitignore] = useState(true);

  const [showReadme, setShowReadme] = useState(false);
  const [readmeContent, setReadmeContent] = useState("");
  const [genBusy, setGenBusy] = useState(false);
  const [publishing, setPublishing] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open || !project) return;
    const cat = project.category || "";
    const sem = project.semester || 0;
    const subj = project.subject || "";
    const uniLabel = config?.universityLabel || "";
    const uniTag = config?.universityTag || "studies";

    setRepoName(project.name.replace(/\s+/g, "-").toLowerCase());
    setIsPrivate(true);
    setCategory(cat);
    setSemester(sem);
    setSubject(subj);
    setDescription(
      cat === "studies"
        ? buildSuggestedDescriptionClient(cat, sem, subj, uniLabel)
        : project.note || ""
    );
    setTopics(buildSuggestedTopicsClient(cat, sem, project.stacks || [], "", uniTag));
    setTopicDraft("");
    setDisableWiki(true);
    setDisableProjects(true);
    setDisableIssues(cat === "studies");
    setGenerateGitignore(true);
    setReadmeContent("");
    setShowReadme(false);
    setError("");
  }, [open, project?.path]);

  if (!project) return null;

  const categories = getCategories(config);
  const uniLabel = config?.universityLabel || "AGH";
  const uniTag = config?.universityTag || "agh";

  const addTopic = (raw: string) => {
    const clean = sanitizeTopicClient(raw);
    if (!clean || topics.includes(clean) || topics.length >= 20) return;
    setTopics((prev) => [...prev, clean]);
    setTopicDraft("");
  };

  const handleAutoFill = () => {
    if (category === "studies") {
      const d = buildSuggestedDescriptionClient(category, semester, subject, uniLabel);
      if (d) setDescription(d);
    }
    setTopics(
      Array.from(
        new Set([
          ...topics,
          ...buildSuggestedTopicsClient(category, semester, project.stacks || [], "", uniTag),
        ])
      ).slice(0, 20)
    );
  };

  const handleGenerateReadme = async (mode: "template" | "ai") => {
    setGenBusy(true);
    setError("");
    try {
      const res = await GenerateProjectReadme(
        types.ReadmeGenerateRequest.createFrom({
          projectPath: project.path,
          mode,
          aiCli: config?.preferredAiCli || "auto",
          customPrompt: config?.readmePromptTemplate || "",
          category,
          semester,
          subject,
          description,
        })
      );
      setReadmeContent(res.content || "");
      setShowReadme(true);
    } catch (err) {
      setError(String(err));
    } finally {
      setGenBusy(false);
    }
  };

  const handleSubmit = async () => {
    setPublishing(true);
    setError("");
    try {
      await onPublish(
        types.PublishRepoOptions.createFrom({
          projectPath: project.path,
          repoName: repoName.trim() || project.name,
          isPrivate,
          description: description.trim(),
          topics,
          disableWiki,
          disableProjects,
          disableIssues,
          generateGitignore,
          readmeContent,
          category,
          semester: category === "studies" ? semester : 0,
          subject: category === "studies" ? subject.trim() : "",
        })
      );
      onOpenChange(false);
    } catch (err) {
      setError(String(err));
    } finally {
      setPublishing(false);
    }
  };

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/55 backdrop-blur-[2px]" />
        <Dialog.Content className="fixed left-1/2 top-1/2 z-50 w-full max-w-2xl max-h-[88vh] -translate-x-1/2 -translate-y-1/2 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-surface)] shadow-2xl flex flex-col outline-none">
          <div className="px-5 py-3.5 border-b border-[var(--border-subtle)] flex items-center justify-between gap-2">
            <div>
              <Dialog.Title className="text-sm font-semibold flex items-center gap-2">
                <UploadCloud className="h-4 w-4 text-sky-500" />
                Publish to GitHub — {project.name}
              </Dialog.Title>
              <p className="text-[11px] text-[var(--text-muted)]">
                Creates the repository with metadata, topics, .gitignore, clean tabs, and optional README.md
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

            <div className="flex flex-wrap items-end gap-3">
              <div className="flex-1 min-w-[200px] space-y-1">
                <label className="font-semibold">Repository Name</label>
                <Input value={repoName} onChange={(e) => setRepoName(e.target.value)} />
              </div>
              <label className="flex items-center gap-2 h-9 px-3 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-canvas)] cursor-pointer">
                <Checkbox checked={isPrivate} onCheckedChange={setIsPrivate} />
                <Lock className="h-3.5 w-3.5 text-amber-500" />
                <span>Private repo</span>
              </label>
            </div>

            {/* Category */}
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-3.5 space-y-2.5">
              <div className="flex items-center justify-between">
                <span className="font-semibold">Category</span>
                <Button size="sm" variant="outline" onClick={handleAutoFill}>
                  <Sparkles className="h-3 w-3 text-sky-500" /> Auto-fill About & Topics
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
                        "rounded-md border px-2.5 py-1 text-[11px] font-medium cursor-pointer",
                        active
                          ? CATEGORY_COLOR_CLASSES[c.color] || CATEGORY_COLOR_CLASSES.neutral
                          : "border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)]"
                      )}
                    >
                      {c.label}
                    </button>
                  );
                })}
              </div>
              {category === "studies" && (
                <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
                  <select
                    value={semester}
                    onChange={(e) => setSemester(Number(e.target.value))}
                    className="h-8 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 text-xs"
                  >
                    <option value={0}>— Semester —</option>
                    {SEMESTERS.map((s) => (
                      <option key={s} value={s}>
                        {uniLabel} Semestr {s}
                      </option>
                    ))}
                  </select>
                  <div className="sm:col-span-2">
                    <Input
                      value={subject}
                      onChange={(e) => setSubject(e.target.value)}
                      placeholder="Full subject name..."
                    />
                  </div>
                </div>
              )}
            </div>

            <div className="space-y-1">
              <label className="font-semibold">Description (About)</label>
              <Input
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                placeholder="e.g. Semester 5 — Distributed Systems"
              />
            </div>

            <div className="space-y-1.5">
              <label className="font-semibold">Topics ({topics.length}/20)</label>
              <div className="flex flex-wrap gap-1.5">
                {topics.map((t) => (
                  <span
                    key={t}
                    className="inline-flex items-center gap-1 rounded-md border border-sky-500/30 bg-sky-500/12 px-2 py-0.5 text-[11px] text-sky-600 dark:text-sky-300"
                  >
                    {t}
                    <button
                      type="button"
                      onClick={() => setTopics((prev) => prev.filter((x) => x !== t))}
                      className="cursor-pointer"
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
                  placeholder="Add topic..."
                />
                <Button size="sm" onClick={() => addTopic(topicDraft)}>
                  <Plus className="h-3.5 w-3.5" /> Add
                </Button>
              </div>
            </div>

            <div className="grid grid-cols-2 gap-2.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-3.5">
              <label className="flex items-center gap-2 cursor-pointer">
                <Checkbox checked={disableWiki} onCheckedChange={setDisableWiki} />
                <span>Disable Wiki tab</span>
              </label>
              <label className="flex items-center gap-2 cursor-pointer">
                <Checkbox checked={disableProjects} onCheckedChange={setDisableProjects} />
                <span>Disable Projects tab</span>
              </label>
              <label className="flex items-center gap-2 cursor-pointer">
                <Checkbox checked={disableIssues} onCheckedChange={setDisableIssues} />
                <span>Disable Issues tab</span>
              </label>
              <label className="flex items-center gap-2 cursor-pointer">
                <Checkbox checked={generateGitignore} onCheckedChange={setGenerateGitignore} />
                <span>Auto .gitignore if missing</span>
              </label>
            </div>

            {/* Optional README */}
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] overflow-hidden">
              <div className="px-3.5 py-2 flex items-center justify-between gap-2">
                <button
                  type="button"
                  onClick={() => setShowReadme((v) => !v)}
                  className="flex items-center gap-1.5 font-semibold cursor-pointer"
                >
                  {showReadme ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
                  <span>
                    Optional README.md {project.hasReadme ? "(exists locally)" : "(recommended)"}
                  </span>
                </button>
                <div className="flex items-center gap-1.5">
                  <Button size="sm" variant="outline" disabled={genBusy} onClick={() => handleGenerateReadme("template")}>
                    Template
                  </Button>
                  {envStatus?.activeAiCli && (
                    <Button size="sm" variant="outline" disabled={genBusy} onClick={() => handleGenerateReadme("ai")}>
                      {genBusy ? <Loader2 className="h-3 w-3 animate-spin" /> : <Sparkles className="h-3 w-3 text-sky-500" />}
                      AI Draft
                    </Button>
                  )}
                </div>
              </div>
              {showReadme && (
                <div className="p-3 border-t border-[var(--border-subtle)]">
                  <textarea
                    value={readmeContent}
                    onChange={(e) => setReadmeContent(e.target.value)}
                    rows={7}
                    className="w-full rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-2 font-mono text-[11px] outline-none focus:border-sky-500"
                    placeholder="Leave empty to keep existing or skip creating README.md"
                  />
                </div>
              )}
            </div>
          </div>

          <div className="px-5 py-3 border-t border-[var(--border-subtle)] flex justify-end gap-2">
            <Button variant="ghost" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button variant="primary" disabled={publishing} onClick={handleSubmit}>
              {publishing ? (
                <Loader2 className="h-3.5 w-3.5 animate-spin" />
              ) : (
                <UploadCloud className="h-3.5 w-3.5" />
              )}
              <span>{publishing ? "Publishing..." : "Create & Push to GitHub"}</span>
            </Button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
