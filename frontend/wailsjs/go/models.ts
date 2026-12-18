export namespace types {
	
	export class ProjectDayCount {
	    projectName: string;
	    projectPath: string;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new ProjectDayCount(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.projectName = source["projectName"];
	        this.projectPath = source["projectPath"];
	        this.count = source["count"];
	    }
	}
	export class ActivityDay {
	    date: string;
	    count: number;
	    cloudOnlyCount: number;
	    topProjects: ProjectDayCount[];
	
	    static createFrom(source: any = {}) {
	        return new ActivityDay(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.date = source["date"];
	        this.count = source["count"];
	        this.cloudOnlyCount = source["cloudOnlyCount"];
	        this.topProjects = this.convertValues(source["topProjects"], ProjectDayCount);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RecentCommitEntry {
	    date: string;
	    dateIso: string;
	    projectName: string;
	    projectPath: string;
	    hash: string;
	    author: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new RecentCommitEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.date = source["date"];
	        this.dateIso = source["dateIso"];
	        this.projectName = source["projectName"];
	        this.projectPath = source["projectPath"];
	        this.hash = source["hash"];
	        this.author = source["author"];
	        this.message = source["message"];
	    }
	}
	export class ProjectActivitySummary {
	    projectName: string;
	    projectPath: string;
	    commits: number;
	    activeDays: number;
	    lastCommitDate: string;
	    sharePercent: number;
	    color: string;
	
	    static createFrom(source: any = {}) {
	        return new ProjectActivitySummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.projectName = source["projectName"];
	        this.projectPath = source["projectPath"];
	        this.commits = source["commits"];
	        this.activeDays = source["activeDays"];
	        this.lastCommitDate = source["lastCommitDate"];
	        this.sharePercent = source["sharePercent"];
	        this.color = source["color"];
	    }
	}
	export class ActivityReport {
	    days: number;
	    onlyMine: boolean;
	    cloudMerged: boolean;
	    userIdentity: string;
	    totalCommits: number;
	    activeDays: number;
	    currentStreak: number;
	    longestStreak: number;
	    weekdayCounts: number[];
	    hourCounts: number[];
	    daily: ActivityDay[];
	    topProjects: ProjectActivitySummary[];
	    recentCommits: RecentCommitEntry[];
	
	    static createFrom(source: any = {}) {
	        return new ActivityReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.days = source["days"];
	        this.onlyMine = source["onlyMine"];
	        this.cloudMerged = source["cloudMerged"];
	        this.userIdentity = source["userIdentity"];
	        this.totalCommits = source["totalCommits"];
	        this.activeDays = source["activeDays"];
	        this.currentStreak = source["currentStreak"];
	        this.longestStreak = source["longestStreak"];
	        this.weekdayCounts = source["weekdayCounts"];
	        this.hourCounts = source["hourCounts"];
	        this.daily = this.convertValues(source["daily"], ActivityDay);
	        this.topProjects = this.convertValues(source["topProjects"], ProjectActivitySummary);
	        this.recentCommits = this.convertValues(source["recentCommits"], RecentCommitEntry);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class CleanupRecord {
	    timestamp: string;
	    projectName: string;
	    label: string;
	    bytesFreed: number;
	    filesDeleted: number;
	
	    static createFrom(source: any = {}) {
	        return new CleanupRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.timestamp = source["timestamp"];
	        this.projectName = source["projectName"];
	        this.label = source["label"];
	        this.bytesFreed = source["bytesFreed"];
	        this.filesDeleted = source["filesDeleted"];
	    }
	}
	export class ArchivedProject {
	    name: string;
	    remoteUrl: string;
	    webUrl: string;
	    deletedAt: string;
	    lastSizeBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new ArchivedProject(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.remoteUrl = source["remoteUrl"];
	        this.webUrl = source["webUrl"];
	        this.deletedAt = source["deletedAt"];
	        this.lastSizeBytes = source["lastSizeBytes"];
	    }
	}
	export class AppConfig {
	    rootDirs: string[];
	    githubUsername: string;
	    containerDirs: string[];
	    hiddenDirs: string[];
	    pinnedDirs: string[];
	    notes: Record<string, string>;
	    tags: Record<string, Array<string>>;
	    customIdePaths: Record<string, string>;
	    theme: string;
	    autoScanOnStartup: boolean;
	    density: string;
	    sortBy: string;
	    sortDesc: boolean;
	    archivedProjects: ArchivedProject[];
	    cleanupHistory: CleanupRecord[];
	
	    static createFrom(source: any = {}) {
	        return new AppConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rootDirs = source["rootDirs"];
	        this.githubUsername = source["githubUsername"];
	        this.containerDirs = source["containerDirs"];
	        this.hiddenDirs = source["hiddenDirs"];
	        this.pinnedDirs = source["pinnedDirs"];
	        this.notes = source["notes"];
	        this.tags = source["tags"];
	        this.customIdePaths = source["customIdePaths"];
	        this.theme = source["theme"];
	        this.autoScanOnStartup = source["autoScanOnStartup"];
	        this.density = source["density"];
	        this.sortBy = source["sortBy"];
	        this.sortDesc = source["sortDesc"];
	        this.archivedProjects = this.convertValues(source["archivedProjects"], ArchivedProject);
	        this.cleanupHistory = this.convertValues(source["cleanupHistory"], CleanupRecord);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class ArtifactEntry {
	    name: string;
	    path: string;
	    relPath: string;
	    kind: string;
	    bytes: number;
	    files: number;
	    // Go type: time
	    modTime: any;
	    safeDefault: boolean;
	    isSensitive: boolean;
	    note?: string;
	
	    static createFrom(source: any = {}) {
	        return new ArtifactEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.relPath = source["relPath"];
	        this.kind = source["kind"];
	        this.bytes = source["bytes"];
	        this.files = source["files"];
	        this.modTime = this.convertValues(source["modTime"], null);
	        this.safeDefault = source["safeDefault"];
	        this.isSensitive = source["isSensitive"];
	        this.note = source["note"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BranchInfo {
	    name: string;
	    isCurrent: boolean;
	    isRemote: boolean;
	    upstream?: string;
	    ahead: number;
	    behind: number;
	    lastCommitHash: string;
	    lastCommitDate: string;
	    lastCommitMsg: string;
	    lastAuthor: string;
	
	    static createFrom(source: any = {}) {
	        return new BranchInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.isCurrent = source["isCurrent"];
	        this.isRemote = source["isRemote"];
	        this.upstream = source["upstream"];
	        this.ahead = source["ahead"];
	        this.behind = source["behind"];
	        this.lastCommitHash = source["lastCommitHash"];
	        this.lastCommitDate = source["lastCommitDate"];
	        this.lastCommitMsg = source["lastCommitMsg"];
	        this.lastAuthor = source["lastAuthor"];
	    }
	}
	
	export class LooseFile {
	    name: string;
	    path: string;
	    bytes: number;
	    // Go type: time
	    modTime: any;
	
	    static createFrom(source: any = {}) {
	        return new LooseFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.bytes = source["bytes"];
	        this.modTime = this.convertValues(source["modTime"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DirNode {
	    name: string;
	    path: string;
	    bytes: number;
	    files: number;
	    dirs: number;
	    isArtifact?: boolean;
	    artifactKind?: string;
	    isSynthetic?: boolean;
	    children?: DirNode[];
	
	    static createFrom(source: any = {}) {
	        return new DirNode(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.bytes = source["bytes"];
	        this.files = source["files"];
	        this.dirs = source["dirs"];
	        this.isArtifact = source["isArtifact"];
	        this.artifactKind = source["artifactKind"];
	        this.isSynthetic = source["isSynthetic"];
	        this.children = this.convertValues(source["children"], DirNode);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class GitInfo {
	    hasGit: boolean;
	    hasRemote: boolean;
	    remoteName: string;
	    remoteUrl: string;
	    normalizedRemote: string;
	    webUrl: string;
	    host: string;
	    owner: string;
	    repoName: string;
	    isOwnedByUser: boolean;
	    currentBranch: string;
	    upstream: string;
	    isDetachedHead: boolean;
	    detachedOnRemote: boolean;
	    modifiedCount: number;
	    stagedCount: number;
	    untrackedCount: number;
	    stashCount: number;
	    aheadCount: number;
	    behindCount: number;
	    totalUnpushedCommits: number;
	    backupStatus: string;
	    backupIssues: string[];
	    localLastHash: string;
	    localLastDate: string;
	    localLastAuthor: string;
	    localLastMsg: string;
	    remoteLatestBranch: string;
	    remoteLatestHash: string;
	    remoteLatestDate: string;
	    remoteLatestAuthor: string;
	    remoteLatestMsg: string;
	    activityState: string;
	    branches: BranchInfo[];
	    sensitiveIgnored: string[];
	    lastFetchedAt?: string;
	    inspectError?: string;
	
	    static createFrom(source: any = {}) {
	        return new GitInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hasGit = source["hasGit"];
	        this.hasRemote = source["hasRemote"];
	        this.remoteName = source["remoteName"];
	        this.remoteUrl = source["remoteUrl"];
	        this.normalizedRemote = source["normalizedRemote"];
	        this.webUrl = source["webUrl"];
	        this.host = source["host"];
	        this.owner = source["owner"];
	        this.repoName = source["repoName"];
	        this.isOwnedByUser = source["isOwnedByUser"];
	        this.currentBranch = source["currentBranch"];
	        this.upstream = source["upstream"];
	        this.isDetachedHead = source["isDetachedHead"];
	        this.detachedOnRemote = source["detachedOnRemote"];
	        this.modifiedCount = source["modifiedCount"];
	        this.stagedCount = source["stagedCount"];
	        this.untrackedCount = source["untrackedCount"];
	        this.stashCount = source["stashCount"];
	        this.aheadCount = source["aheadCount"];
	        this.behindCount = source["behindCount"];
	        this.totalUnpushedCommits = source["totalUnpushedCommits"];
	        this.backupStatus = source["backupStatus"];
	        this.backupIssues = source["backupIssues"];
	        this.localLastHash = source["localLastHash"];
	        this.localLastDate = source["localLastDate"];
	        this.localLastAuthor = source["localLastAuthor"];
	        this.localLastMsg = source["localLastMsg"];
	        this.remoteLatestBranch = source["remoteLatestBranch"];
	        this.remoteLatestHash = source["remoteLatestHash"];
	        this.remoteLatestDate = source["remoteLatestDate"];
	        this.remoteLatestAuthor = source["remoteLatestAuthor"];
	        this.remoteLatestMsg = source["remoteLatestMsg"];
	        this.activityState = source["activityState"];
	        this.branches = this.convertValues(source["branches"], BranchInfo);
	        this.sensitiveIgnored = source["sensitiveIgnored"];
	        this.lastFetchedAt = source["lastFetchedAt"];
	        this.inspectError = source["inspectError"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Project {
	    id: string;
	    name: string;
	    path: string;
	    rootDir: string;
	    parentGroup?: string;
	    isSelf: boolean;
	    suggestedContainer: boolean;
	    isContainer: boolean;
	    suggestedTool: boolean;
	    isHidden: boolean;
	    isPinned: boolean;
	    note: string;
	    tags: string[];
	    stacks: string[];
	    unityVersion?: string;
	    unityProjectPath?: string;
	    totalBytes: number;
	    totalFiles: number;
	    totalDirs: number;
	    // Go type: time
	    lastModified: any;
	    artifacts: ArtifactEntry[];
	    reclaimableBytes: number;
	    git: GitInfo;
	    duplicateRemotePaths?: string[];
	    relatedProjectPaths?: string[];
	    recommendedIde: string;
	    diskTree?: DirNode;
	
	    static createFrom(source: any = {}) {
	        return new Project(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.rootDir = source["rootDir"];
	        this.parentGroup = source["parentGroup"];
	        this.isSelf = source["isSelf"];
	        this.suggestedContainer = source["suggestedContainer"];
	        this.isContainer = source["isContainer"];
	        this.suggestedTool = source["suggestedTool"];
	        this.isHidden = source["isHidden"];
	        this.isPinned = source["isPinned"];
	        this.note = source["note"];
	        this.tags = source["tags"];
	        this.stacks = source["stacks"];
	        this.unityVersion = source["unityVersion"];
	        this.unityProjectPath = source["unityProjectPath"];
	        this.totalBytes = source["totalBytes"];
	        this.totalFiles = source["totalFiles"];
	        this.totalDirs = source["totalDirs"];
	        this.lastModified = this.convertValues(source["lastModified"], null);
	        this.artifacts = this.convertValues(source["artifacts"], ArtifactEntry);
	        this.reclaimableBytes = source["reclaimableBytes"];
	        this.git = this.convertValues(source["git"], GitInfo);
	        this.duplicateRemotePaths = source["duplicateRemotePaths"];
	        this.relatedProjectPaths = source["relatedProjectPaths"];
	        this.recommendedIde = source["recommendedIde"];
	        this.diskTree = this.convertValues(source["diskTree"], DirNode);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DashboardSnapshot {
	    projects: Project[];
	    looseFiles: LooseFile[];
	    totalBytes: number;
	    totalFiles: number;
	    totalDirs: number;
	    reclaimableBytes: number;
	    scanDurationMs: number;
	    // Go type: time
	    scannedAt: any;
	    fromCache: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DashboardSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.projects = this.convertValues(source["projects"], Project);
	        this.looseFiles = this.convertValues(source["looseFiles"], LooseFile);
	        this.totalBytes = source["totalBytes"];
	        this.totalFiles = source["totalFiles"];
	        this.totalDirs = source["totalDirs"];
	        this.reclaimableBytes = source["reclaimableBytes"];
	        this.scanDurationMs = source["scanDurationMs"];
	        this.scannedAt = this.convertValues(source["scannedAt"], null);
	        this.fromCache = source["fromCache"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DetectedIDE {
	    id: string;
	    name: string;
	    kind: string;
	    path: string;
	    version?: string;
	    found: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DetectedIDE(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.path = source["path"];
	        this.version = source["version"];
	        this.found = source["found"];
	    }
	}
	
	export class EnvVarEntry {
	    key: string;
	    value: string;
	    line: number;
	
	    static createFrom(source: any = {}) {
	        return new EnvVarEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.value = source["value"];
	        this.line = source["line"];
	    }
	}
	export class EnvFileSummary {
	    relPath: string;
	    fullPath: string;
	    vars: EnvVarEntry[];
	    missingFromExample: string[];
	    extraNotInExample: string[];
	
	    static createFrom(source: any = {}) {
	        return new EnvFileSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.relPath = source["relPath"];
	        this.fullPath = source["fullPath"];
	        this.vars = this.convertValues(source["vars"], EnvVarEntry);
	        this.missingFromExample = source["missingFromExample"];
	        this.extraNotInExample = source["extraNotInExample"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class GitHubRepo {
	    name: string;
	    fullName: string;
	    description: string;
	    url: string;
	    sshUrl: string;
	    isPrivate: boolean;
	    isArchived: boolean;
	    pushedAt: string;
	    diskUsageKb: number;
	    primaryLanguage: string;
	    clonedLocalPath?: string;
	
	    static createFrom(source: any = {}) {
	        return new GitHubRepo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.fullName = source["fullName"];
	        this.description = source["description"];
	        this.url = source["url"];
	        this.sshUrl = source["sshUrl"];
	        this.isPrivate = source["isPrivate"];
	        this.isArchived = source["isArchived"];
	        this.pushedAt = source["pushedAt"];
	        this.diskUsageKb = source["diskUsageKb"];
	        this.primaryLanguage = source["primaryLanguage"];
	        this.clonedLocalPath = source["clonedLocalPath"];
	    }
	}
	
	export class InitialState {
	    config: AppConfig;
	    snapshot: DashboardSnapshot;
	    detectedIdes: DetectedIDE[];
	    selfPath: string;
	
	    static createFrom(source: any = {}) {
	        return new InitialState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.config = this.convertValues(source["config"], AppConfig);
	        this.snapshot = this.convertValues(source["snapshot"], DashboardSnapshot);
	        this.detectedIdes = this.convertValues(source["detectedIdes"], DetectedIDE);
	        this.selfPath = source["selfPath"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LargeFileEntry {
	    name: string;
	    path: string;
	    projectName: string;
	    projectPath: string;
	    bytes: number;
	    // Go type: time
	    modTime: any;
	    inGitRepo: boolean;
	    isGitTracked: boolean;
	    suggestLfs: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LargeFileEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.projectName = source["projectName"];
	        this.projectPath = source["projectPath"];
	        this.bytes = source["bytes"];
	        this.modTime = this.convertValues(source["modTime"], null);
	        this.inGitRepo = source["inGitRepo"];
	        this.isGitTracked = source["isGitTracked"];
	        this.suggestLfs = source["suggestLfs"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ListeningPort {
	    port: number;
	    address: string;
	    pid: number;
	    processName: string;
	    url: string;
	
	    static createFrom(source: any = {}) {
	        return new ListeningPort(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.port = source["port"];
	        this.address = source["address"];
	        this.pid = source["pid"];
	        this.processName = source["processName"];
	        this.url = source["url"];
	    }
	}
	
	
	
	export class ProjectArtifacts {
	    projectPath: string;
	    smartArtifacts: ArtifactEntry[];
	    gitIgnored: ArtifactEntry[];
	    totalSmartBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new ProjectArtifacts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.projectPath = source["projectPath"];
	        this.smartArtifacts = this.convertValues(source["smartArtifacts"], ArtifactEntry);
	        this.gitIgnored = this.convertValues(source["gitIgnored"], ArtifactEntry);
	        this.totalSmartBytes = source["totalSmartBytes"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class ProjectHealth {
	    packageManager?: string;
	    frameworks: string[];
	    details: Record<string, string>;
	    pythonVenvStatus: string;
	    pythonVenvDetail?: string;
	    unityEditorInstalled: boolean;
	    warnings: string[];
	
	    static createFrom(source: any = {}) {
	        return new ProjectHealth(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.packageManager = source["packageManager"];
	        this.frameworks = source["frameworks"];
	        this.details = source["details"];
	        this.pythonVenvStatus = source["pythonVenvStatus"];
	        this.pythonVenvDetail = source["pythonVenvDetail"];
	        this.unityEditorInstalled = source["unityEditorInstalled"];
	        this.warnings = source["warnings"];
	    }
	}
	
	export class RunnableScript {
	    id: string;
	    name: string;
	    command: string;
	    source: string;
	
	    static createFrom(source: any = {}) {
	        return new RunnableScript(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.command = source["command"];
	        this.source = source["source"];
	    }
	}
	export class RunningProcessInfo {
	    projectPath: string;
	    projectName: string;
	    scriptId: string;
	    scriptName: string;
	    command: string;
	    pid: number;
	    status: string;
	    detectedUrl?: string;
	    recentLines: string[];
	    startedAt: string;
	    exitError?: string;
	
	    static createFrom(source: any = {}) {
	        return new RunningProcessInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.projectPath = source["projectPath"];
	        this.projectName = source["projectName"];
	        this.scriptId = source["scriptId"];
	        this.scriptName = source["scriptName"];
	        this.command = source["command"];
	        this.pid = source["pid"];
	        this.status = source["status"];
	        this.detectedUrl = source["detectedUrl"];
	        this.recentLines = source["recentLines"];
	        this.startedAt = source["startedAt"];
	        this.exitError = source["exitError"];
	    }
	}
	export class StashEntry {
	    index: number;
	    ref: string;
	    branch: string;
	    message: string;
	    date: string;
	
	    static createFrom(source: any = {}) {
	        return new StashEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.ref = source["ref"];
	        this.branch = source["branch"];
	        this.message = source["message"];
	        this.date = source["date"];
	    }
	}
	export class WorkingChange {
	    code: string;
	    path: string;
	    staged: boolean;
	
	    static createFrom(source: any = {}) {
	        return new WorkingChange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.path = source["path"];
	        this.staged = source["staged"];
	    }
	}

}

