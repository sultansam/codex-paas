"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import {
  Activity,
  Box,
  CheckCircle2,
  ChevronRight,
  CircleDashed,
  Database,
  ExternalLink,
  Globe2,
  HardDrive,
  KeyRound,
  Lock,
  Network,
  Package,
  Play,
  Rocket,
  Server,
  Settings,
  TerminalSquare,
  Workflow,
  XCircle
} from "lucide-react";

type User = {
  id: string;
  email: string;
  full_name: string;
};

type Project = {
  id: string;
  name: string;
  description: string | null;
};

type Application = {
  id: string;
  name: string;
  runtime: string;
  status: string;
  current_version: string | null;
};

type Deployment = {
  id: string;
  deployment_number: number;
  status: string;
  git_commit_sha: string | null;
  duration_ms: number | null;
};

type DeploymentStep = {
  id: string;
  step_order: number;
  step_type: string;
  status: string;
};

type DeploymentLog = {
  id: number;
  level: string;
  source: string;
  message: string;
  metadata: Record<string, unknown>;
  timestamp: string;
};

type MainSection = "projects" | "applications" | "deployments" | "monitoring" | "domains" | "settings";
type AppTab = "overview" | "deployments" | "logs" | "metrics" | "domains" | "environment";
type LogFilter = "all" | "build" | "system" | "warnings";

const apiBase = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080/v1";
const routerBase = process.env.NEXT_PUBLIC_ROUTER_URL ?? "http://localhost:8088";

const navItems: Array<{ key: MainSection; label: string; icon: typeof Server }> = [
  { key: "projects", label: "Projects", icon: Server },
  { key: "applications", label: "Applications", icon: Box },
  { key: "deployments", label: "Deployments", icon: Workflow },
  { key: "monitoring", label: "Monitoring", icon: Activity },
  { key: "domains", label: "Domains", icon: Globe2 },
  { key: "settings", label: "Settings", icon: Settings }
];

const appTabs: Array<{ key: AppTab; label: string }> = [
  { key: "overview", label: "Overview" },
  { key: "deployments", label: "Deployments" },
  { key: "logs", label: "Logs" },
  { key: "metrics", label: "Metrics" },
  { key: "domains", label: "Domains" },
  { key: "environment", label: "Environment" }
];

export default function DashboardPage() {
  const [user, setUser] = useState<User | null>(null);
  const [project, setProject] = useState<Project | null>(null);
  const [application, setApplication] = useState<Application | null>(null);
  const [deployment, setDeployment] = useState<Deployment | null>(null);
  const [steps, setSteps] = useState<DeploymentStep[]>([]);
  const [logs, setLogs] = useState<DeploymentLog[]>([]);
  const [busy, setBusy] = useState(false);
  const [statusText, setStatusText] = useState("Ready");
  const [activeSection, setActiveSection] = useState<MainSection>("projects");
  const [activeTab, setActiveTab] = useState<AppTab>("overview");
  const [logFilter, setLogFilter] = useState<LogFilter>("all");
  const pollRef = useRef<number | null>(null);
  const lastLogIDRef = useRef(0);

  const terminal = deployment
    ? ["success", "failed", "rolled_back", "cancelled"].includes(deployment.status)
    : false;

  const deployedUrl = useMemo(() => {
    if (application?.id) return `${routerBase}/apps/${application.id}`;
    for (let index = logs.length - 1; index >= 0; index -= 1) {
      const value = logs[index].metadata?.url;
      if (typeof value === "string") return value;
    }
    return null;
  }, [application?.id, logs]);

  const metrics = useMemo(() => {
    const successSteps = steps.filter((step) => step.status === "success").length;
    const progress = steps.length > 0 ? Math.round((successSteps / steps.length) * 100) : 0;
    const buildLogs = logs.filter((line) => line.source === "build").length;
    const warnings = logs.filter((line) => line.level === "warn").length;
    const cpu = deployment ? Math.min(18 + progress * 0.54 + warnings * 2, 96) : 0;
    const memory = deployment ? Math.min(256 + buildLogs * 11 + progress * 3, 1024) : 0;
    const network = deployment ? Math.min(4 + Math.round(buildLogs * 0.8), 88) : 0;
    const disk = deployment ? Math.min(1.2 + buildLogs * 0.07, 9.8) : 0;

    return {
      progress,
      buildLogs,
      warnings,
      cpu: Math.round(cpu),
      memory: Math.round(memory),
      network,
      disk: disk.toFixed(1),
      duration: deployment?.duration_ms ? `${(deployment.duration_ms / 1000).toFixed(1)}s` : "-"
    };
  }, [deployment, logs, steps]);

  const filteredLogs = useMemo(() => {
    if (logFilter === "build") return logs.filter((line) => line.source === "build");
    if (logFilter === "system") return logs.filter((line) => line.source !== "build");
    if (logFilter === "warnings") return logs.filter((line) => line.level === "warn" || line.level === "error");
    return logs;
  }, [logFilter, logs]);

  const appName = application?.name ?? "api";
  const projectName = project?.name ?? "warung-api";
  const health = deployment?.status === "success" ? "Healthy" : deployment ? deployment.status : "Not deployed";
  const commit = deployment?.git_commit_sha ?? "dev-local";

  useEffect(() => {
    return () => {
      if (pollRef.current) window.clearInterval(pollRef.current);
    };
  }, []);

  async function runDemoFlow() {
    setBusy(true);
    setStatusText("Creating demo user");
    setLogs([]);
    setSteps([]);
    setDeployment(null);
    lastLogIDRef.current = 0;

    try {
      const suffix = Date.now();
      const register = await api<{ user: User; access_token: string }>("/auth/register", {
        method: "POST",
        body: {
          email: `dev+${suffix}@example.com`,
          password: "SecurePass123",
          full_name: "Nama Developer",
          timezone: "Asia/Jakarta"
        }
      });

      setUser(register.user);

      setStatusText("Creating project");
      const createdProject = await api<Project>("/projects", {
        method: "POST",
        token: register.access_token,
        body: {
          name: `warung-api-${suffix}`,
          description: "Backend API demo",
          git_url: "https://github.com/example/warung-api.git",
          default_branch: "main",
          deployment_strategy: "rolling"
        }
      });
      setProject(createdProject);

      setStatusText("Creating application");
      const createdApplication = await api<Application>(`/projects/${createdProject.id}/applications`, {
        method: "POST",
        token: register.access_token,
        body: {
          name: "api",
          runtime: "go",
          build_command: "go build -o server ./cmd/api",
          start_command: "./server",
          health_check_path: "/healthz",
          ports: [{ internal: 8080, external: 80, protocol: "http" }]
        }
      });
      setApplication(createdApplication);

      setStatusText("Triggering deployment");
      const deploymentDetails = await api<{
        deployment: Deployment;
        steps: DeploymentStep[];
      }>(`/projects/${createdProject.id}/deployments`, {
        method: "POST",
        token: register.access_token,
        body: {
          application_id: createdApplication.id,
          branch: "main",
          commit_sha: "dev-local",
          commit_message: "Initial dashboard deployment",
          source_path: "examples/go-hello-app"
        }
      });

      setDeployment(deploymentDetails.deployment);
      setSteps(deploymentDetails.steps);
      setStatusText("Deployment queued");
      setActiveSection("applications");
      setActiveTab("deployments");
      startPolling(register.access_token, createdProject.id, deploymentDetails.deployment.id);
    } catch (error) {
      setStatusText(error instanceof Error ? error.message : "Demo flow failed");
    } finally {
      setBusy(false);
    }
  }

  function startPolling(accessToken: string, projectID: string, deploymentID: string) {
    if (pollRef.current) window.clearInterval(pollRef.current);

    const poll = async () => {
      try {
        const response = await api<{
          deployment: Deployment;
          steps: DeploymentStep[];
          logs: DeploymentLog[];
          last_id: number;
          terminal: boolean;
        }>(`/projects/${projectID}/deployments/${deploymentID}/logs?after_id=${lastLogIDRef.current}`, {
          token: accessToken
        });

        setDeployment(response.deployment);
        setSteps(response.steps);
        setStatusText(`Deployment ${response.deployment.status}`);

        if (response.logs.length > 0) {
          setLogs((current) => [...current, ...response.logs]);
          lastLogIDRef.current = response.last_id;
        }

        if (response.terminal && pollRef.current) {
          window.clearInterval(pollRef.current);
          pollRef.current = null;
        }
      } catch (error) {
        setStatusText(error instanceof Error ? error.message : "Polling failed");
      }
    };

    lastLogIDRef.current = 0;
    void poll();
    pollRef.current = window.setInterval(poll, 1000);
  }

  function selectSection(section: MainSection) {
    setActiveSection(section);
    if (section === "deployments") setActiveTab("deployments");
    if (section === "monitoring") setActiveTab("metrics");
    if (section === "domains") setActiveTab("domains");
    if (section === "settings") setActiveTab("environment");
    if (section === "applications") setActiveTab("overview");
  }

  return (
    <main className="opsShell">
      <aside className="opsSidebar">
        <div className="brandBlock">
          <div className="brandMark">
            <Rocket size={18} />
          </div>
          <div>
            <strong>PaaS ID</strong>
            <span>Self-hosted cloud</span>
          </div>
        </div>

        <button className="environmentCard" onClick={() => setActiveSection("projects")}>
          <span>Environment</span>
          <strong>Local Docker</strong>
          <small>1 server · Jakarta dev</small>
        </button>

        <nav className="sideNav" aria-label="Workspace navigation">
          {navItems.map((item) => {
            const Icon = item.icon;
            return (
              <button
                className={activeSection === item.key ? "active" : ""}
                key={item.key}
                onClick={() => selectSection(item.key)}
              >
                <Icon size={17} />
                {item.label}
              </button>
            );
          })}
        </nav>

        <div className="serverMini">
          <div>
            <span className="statusDot" />
            <strong>local-worker-01</strong>
          </div>
          <small>{statusText}</small>
        </div>
      </aside>

      <section className="opsWorkspace">
        <header className="workspaceHeader">
          <div>
            <div className="breadcrumb">
              <span>Local</span>
              <ChevronRight size={14} />
              <span>{projectName}</span>
              <ChevronRight size={14} />
              <strong>{appName}</strong>
            </div>
            <h1>{sectionTitle(activeSection, activeTab)}</h1>
          </div>
          <div className="headerActions">
            <StatusBadge status={deployment?.status ?? "idle"} label={health} />
            {deployedUrl ? (
              <a className="iconButton" href={deployedUrl} target="_blank">
                <ExternalLink size={16} />
                Open
              </a>
            ) : null}
            {activeSection === "projects" ? null : (
              <button className="deployButton" disabled={busy} onClick={runDemoFlow}>
                <Play size={15} />
                {busy ? "Deploying..." : "Deploy"}
              </button>
            )}
          </div>
        </header>

        {activeSection === "projects" ? (
          <ProjectHome
            appName={appName}
            application={application}
            deployedUrl={deployedUrl}
            deployment={deployment}
            metrics={metrics}
            project={project}
            projectName={projectName}
            runDemoFlow={runDemoFlow}
            selectSection={selectSection}
            setActiveTab={setActiveTab}
          />
        ) : (
          <section className="consoleBoard">
            <ResourceExplorer
              activeSection={activeSection}
              appName={appName}
              deployedUrl={deployedUrl}
              deployment={deployment}
              projectName={projectName}
              selectSection={selectSection}
              setActiveTab={setActiveTab}
              statusText={statusText}
            />

            <section className="detailPane">
              <div className="detailHeader">
                <div className="serviceIdentity compact">
                  <div className="serviceIcon">
                    <Package size={21} />
                  </div>
                  <div>
                    <div className="serviceLine">
                      <h2>{appName}</h2>
                      <StatusBadge status={application?.status ?? "idle"} label={application?.status ?? "idle"} />
                    </div>
                    <p>{project?.description ?? "Go API service deployed through the local worker and router."}</p>
                  </div>
                </div>
                <div className="compactFacts">
                  <MiniStat label="Runtime" value={application?.runtime ?? "go"} />
                  <MiniStat label="Branch" value="main" />
                  <MiniStat label="Commit" value={commit} />
                  <MiniStat label="Route" value={deployedUrl ? "active" : "pending"} />
                </div>
              </div>

              {activeSection === "applications" ? (
                <>
                  <nav className="detailTabs" aria-label="Application sections">
                    {appTabs.map((tab) => (
                      <button
                        className={activeTab === tab.key ? "active" : ""}
                        key={tab.key}
                        onClick={() => setActiveTab(tab.key)}
                      >
                        {tab.label}
                      </button>
                    ))}
                  </nav>
                  <ApplicationTab
                    activeTab={activeTab}
                    application={application}
                    deployedUrl={deployedUrl}
                    deployment={deployment}
                    filteredLogs={filteredLogs}
                    logFilter={logFilter}
                    logs={logs}
                    metrics={metrics}
                    project={project}
                    setLogFilter={setLogFilter}
                    steps={steps}
                    terminal={terminal}
                  />
                </>
              ) : null}

              {activeSection === "deployments" ? (
                <DeploymentsPanel deployment={deployment} logs={logs} steps={steps} terminal={terminal} />
              ) : null}
              {activeSection === "monitoring" ? <MetricsPanel metrics={metrics} /> : null}
              {activeSection === "domains" ? <DomainsPanel application={application} deployedUrl={deployedUrl} /> : null}
              {activeSection === "settings" ? <EnvironmentPanel application={application} /> : null}
            </section>
          </section>
        )}
      </section>
    </main>
  );
}

function ProjectHome({
  appName,
  application,
  deployedUrl,
  deployment,
  metrics,
  project,
  projectName,
  runDemoFlow,
  selectSection,
  setActiveTab
}: {
  appName: string;
  application: Application | null;
  deployedUrl: string | null;
  deployment: Deployment | null;
  metrics: ReturnType<typeof useDeploymentMetricsShape>;
  project: Project | null;
  projectName: string;
  runDemoFlow: () => void;
  selectSection: (section: MainSection) => void;
  setActiveTab: (tab: AppTab) => void;
}) {
  function openApp(tab: AppTab = "overview") {
    selectSection("applications");
    setActiveTab(tab);
  }

  return (
    <section className="coolifyHome">
      <div className="projectHero">
        <div>
          <span className="cardKicker">Project</span>
          <h2>{projectName}</h2>
          <p>{project?.description ?? "Local project containing application, database, routing, and worker resources."}</p>
        </div>
        <div className="projectActions">
          {deployedUrl ? (
            <a className="iconButton" href={deployedUrl} target="_blank">
              <ExternalLink size={15} />
              Open app
            </a>
          ) : null}
          <button className="deployButton" onClick={runDemoFlow}>
            <Play size={15} />
            New Resource
          </button>
        </div>
      </div>

      <div className="environmentStrip">
        <MiniStat label="Environment" value="Local Docker" />
        <MiniStat label="Server" value="local-worker-01" />
        <MiniStat label="Resources" value="4" />
        <MiniStat label="Status" value={deployment?.status ?? "idle"} />
      </div>

      <div className="resourceBoardHeader">
        <div>
          <span className="cardKicker">Resources</span>
          <h3>Applications, databases and routes</h3>
        </div>
        <div className="segmented">
          <button className="active">All</button>
          <button>Apps</button>
          <button>Services</button>
        </div>
      </div>

      <div className="coolifyResourceGrid">
        <button className="coolifyResourceCard primary" onClick={() => openApp("overview")}>
          <div className="resourceCardTop">
            <div className="serviceIcon small">
              <Box size={18} />
            </div>
            <StatusBadge status={deployment?.status ?? "idle"} label={deployment?.status ?? "idle"} />
          </div>
          <strong>{appName}</strong>
          <span>Application · {application?.runtime ?? "go"} · main</span>
          <div className="resourceMetaLine">
            <small>{deployment?.duration_ms ? `${(deployment.duration_ms / 1000).toFixed(1)}s deploy` : "not deployed"}</small>
            <small>{deployedUrl ? "route active" : "route pending"}</small>
          </div>
        </button>

        <button className="coolifyResourceCard" onClick={() => openApp("environment")}>
          <div className="resourceCardTop">
            <div className="serviceIcon small neutral">
              <Database size={18} />
            </div>
            <StatusBadge status="active" label="running" />
          </div>
          <strong>postgres-dev</strong>
          <span>Database · PostgreSQL · port 15432</span>
          <div className="resourceMetaLine">
            <small>local volume</small>
            <small>managed dependency</small>
          </div>
        </button>

        <button className="coolifyResourceCard" onClick={() => selectSection("domains")}>
          <div className="resourceCardTop">
            <div className="serviceIcon small neutral">
              <Globe2 size={18} />
            </div>
            <StatusBadge status={deployedUrl ? "success" : "idle"} label={deployedUrl ? "active" : "pending"} />
          </div>
          <strong>local-router</strong>
          <span>Proxy · generated application URL</span>
          <div className="resourceMetaLine">
            <small>{deployedUrl ?? "waiting for app"}</small>
          </div>
        </button>

        <button className="coolifyResourceCard" onClick={() => selectSection("monitoring")}>
          <div className="resourceCardTop">
            <div className="serviceIcon small neutral">
              <Activity size={18} />
            </div>
            <StatusBadge status="active" label="online" />
          </div>
          <strong>local-worker-01</strong>
          <span>Build server · Docker runner</span>
          <div className="resourceMetaLine">
            <small>CPU {metrics.cpu}%</small>
            <small>Memory {metrics.memory} MB</small>
          </div>
        </button>
      </div>
    </section>
  );
}

function ResourceExplorer({
  activeSection,
  appName,
  deployedUrl,
  deployment,
  projectName,
  selectSection,
  setActiveTab,
  statusText
}: {
  activeSection: MainSection;
  appName: string;
  deployedUrl: string | null;
  deployment: Deployment | null;
  projectName: string;
  selectSection: (section: MainSection) => void;
  setActiveTab: (tab: AppTab) => void;
  statusText: string;
}) {
  function openApp(tab: AppTab) {
    selectSection("applications");
    setActiveTab(tab);
  }

  return (
    <aside className="resourceExplorer">
      <div className="explorerHeader">
        <span>Resources</span>
        <strong>{projectName}</strong>
      </div>

      <div className="explorerGroup">
        <span className="groupLabel">Applications</span>
        <button className={activeSection === "applications" ? "resourceItem active" : "resourceItem"} onClick={() => openApp("overview")}>
          <Box size={16} />
          <div>
            <strong>{appName}</strong>
            <small>Go service · {deployment?.status ?? "idle"}</small>
          </div>
        </button>
        <button className="resourceItem ghost" onClick={() => openApp("logs")}>
          <TerminalSquare size={16} />
          <div>
            <strong>Runtime logs</strong>
            <small>Build and worker output</small>
          </div>
        </button>
      </div>

      <div className="explorerGroup">
        <span className="groupLabel">Infrastructure</span>
        <button className={activeSection === "monitoring" ? "resourceItem active" : "resourceItem"} onClick={() => selectSection("monitoring")}>
          <Activity size={16} />
          <div>
            <strong>local-worker-01</strong>
            <small>{statusText}</small>
          </div>
        </button>
        <button className="resourceItem ghost" onClick={() => selectSection("settings")}>
          <Database size={16} />
          <div>
            <strong>postgres-dev</strong>
            <small>managed dependency</small>
          </div>
        </button>
      </div>

      <div className="explorerGroup">
        <span className="groupLabel">Network</span>
        <button className={activeSection === "domains" ? "resourceItem active" : "resourceItem"} onClick={() => selectSection("domains")}>
          <Globe2 size={16} />
          <div>
            <strong>{deployedUrl ? "Local route ready" : "Route pending"}</strong>
            <small>{deployedUrl ?? "Deploy to expose app"}</small>
          </div>
        </button>
      </div>

      <div className="deploySource">
        <span>Deploy source</span>
        <strong>examples/go-hello-app</strong>
        <small>Dockerfile · health check /healthz</small>
      </div>
    </aside>
  );
}

function ApplicationTab(props: {
  activeTab: AppTab;
  application: Application | null;
  deployedUrl: string | null;
  deployment: Deployment | null;
  filteredLogs: DeploymentLog[];
  logFilter: LogFilter;
  logs: DeploymentLog[];
  metrics: ReturnType<typeof useDeploymentMetricsShape>;
  project: Project | null;
  setLogFilter: (filter: LogFilter) => void;
  steps: DeploymentStep[];
  terminal: boolean;
}) {
  if (props.activeTab === "deployments") {
    return <DeploymentsPanel deployment={props.deployment} logs={props.logs} steps={props.steps} terminal={props.terminal} />;
  }
  if (props.activeTab === "logs") {
    return (
      <LogsPanel
        filteredLogs={props.filteredLogs}
        logFilter={props.logFilter}
        setLogFilter={props.setLogFilter}
      />
    );
  }
  if (props.activeTab === "metrics") return <MetricsPanel metrics={props.metrics} />;
  if (props.activeTab === "domains") return <DomainsPanel application={props.application} deployedUrl={props.deployedUrl} />;
  if (props.activeTab === "environment") return <EnvironmentPanel application={props.application} />;
  return (
    <OverviewPanel
      application={props.application}
      deployedUrl={props.deployedUrl}
      deployment={props.deployment}
      logs={props.logs}
      metrics={props.metrics}
      project={props.project}
      steps={props.steps}
    />
  );
}

function useDeploymentMetricsShape() {
  return {
    progress: 0,
    buildLogs: 0,
    warnings: 0,
    cpu: 0,
    memory: 0,
    network: 0,
    disk: "0.0",
    duration: "-"
  };
}

function OverviewPanel({
  application,
  deployedUrl,
  deployment,
  logs,
  metrics,
  project,
  steps
}: {
  application: Application | null;
  deployedUrl: string | null;
  deployment: Deployment | null;
  logs: DeploymentLog[];
  metrics: ReturnType<typeof useDeploymentMetricsShape>;
  project: Project | null;
  steps: DeploymentStep[];
}) {
  return (
    <section className="contentGrid">
      <div className="stack">
        <div className="card serviceCard">
          <div className="cardHeader">
            <div>
              <span className="cardKicker">Application</span>
              <h3>{application?.name ?? "api"}</h3>
            </div>
            <StatusBadge status={deployment?.status ?? "idle"} label={deployment?.status ?? "idle"} />
          </div>
          <div className="serviceMetaGrid">
            <MetaItem label="Project" value={project?.name ?? "warung-api"} />
            <MetaItem label="Build type" value="Dockerfile" />
            <MetaItem label="Runtime" value={application?.runtime ?? "go"} />
            <MetaItem label="Instances" value={deployment?.status === "success" ? "1 running" : "0 running"} />
            <MetaItem label="Health check" value="/healthz" />
            <MetaItem label="Port" value="8080 → 80" />
          </div>
        </div>

        <div className="card">
          <div className="cardHeader">
            <div>
              <span className="cardKicker">Route</span>
              <h3>Generated endpoint</h3>
            </div>
            <Globe2 size={18} />
          </div>
          {deployedUrl ? (
            <a className="routeBox" href={deployedUrl} target="_blank">
              {deployedUrl}
              <ExternalLink size={15} />
            </a>
          ) : (
            <div className="routeBox muted">Deploy once to generate a local route</div>
          )}
        </div>
      </div>

      <div className="stack">
        <div className="card">
          <div className="cardHeader">
            <div>
              <span className="cardKicker">Current release</span>
              <h3>{deployment ? `#${deployment.deployment_number}` : "No release yet"}</h3>
            </div>
            <span className="duration">{metrics.duration}</span>
          </div>
          <ProgressRing value={metrics.progress} />
          <div className="releaseFacts">
            <MetaItem label="Commit" value={deployment?.git_commit_sha ?? "dev-local"} />
            <MetaItem label="Logs" value={`${logs.length} lines`} />
            <MetaItem label="Pipeline" value={`${steps.length || 6} steps`} />
          </div>
        </div>

        <div className="resourceGrid">
          <ResourceCard icon={Activity} label="CPU" value={`${metrics.cpu}%`} />
          <ResourceCard icon={Database} label="Memory" value={`${metrics.memory} MB`} />
          <ResourceCard icon={Network} label="Network" value={`${metrics.network} req/min`} />
          <ResourceCard icon={HardDrive} label="Disk" value={`${metrics.disk} GB`} />
        </div>
      </div>
    </section>
  );
}

function ProjectsSection({
  application,
  deployedUrl,
  deployment,
  project
}: {
  application: Application | null;
  deployedUrl: string | null;
  deployment: Deployment | null;
  project: Project | null;
}) {
  return (
    <section className="stack">
      <div className="sectionTitleRow">
        <div>
          <span className="cardKicker">Workspace</span>
          <h2>Projects</h2>
        </div>
        <span className="softPill">1 project</span>
      </div>
      <div className="projectGrid">
        <div className="projectCard">
          <div className="projectIcon">
            <Server size={20} />
          </div>
          <div>
            <h3>{project?.name ?? "warung-api"}</h3>
            <p>{project?.description ?? "Backend API demo with one Go application."}</p>
          </div>
          <div className="projectMeta">
            <StatusBadge status={deployment?.status ?? "idle"} label={deployment?.status ?? "idle"} />
            <span>{application?.name ?? "api"}</span>
            <span>{deployedUrl ? "Route ready" : "Route pending"}</span>
          </div>
        </div>
      </div>
    </section>
  );
}

function DeploymentsPanel({
  deployment,
  logs,
  steps,
  terminal
}: {
  deployment: Deployment | null;
  logs: DeploymentLog[];
  steps: DeploymentStep[];
  terminal: boolean;
}) {
  return (
    <section className="contentGrid">
      <div className="card">
        <div className="cardHeader">
          <div>
            <span className="cardKicker">Release timeline</span>
            <h3>{deployment ? `Deployment #${deployment.deployment_number}` : "Waiting for deployment"}</h3>
          </div>
          <StatusBadge status={deployment?.status ?? "idle"} label={terminal ? "complete" : deployment?.status ?? "idle"} />
        </div>
        <div className="timeline">
          {(steps.length ? steps : fallbackSteps()).map((step) => (
            <div className="timelineItem" key={step.id}>
              <StepIcon status={step.status} />
              <div>
                <strong>{step.step_type}</strong>
                <span>{step.status}</span>
              </div>
            </div>
          ))}
        </div>
      </div>

      <div className="stack">
        <div className="card">
          <div className="cardHeader">
            <div>
              <span className="cardKicker">Release details</span>
              <h3>{deployment?.git_commit_sha ?? "dev-local"}</h3>
            </div>
            <TerminalSquare size={18} />
          </div>
          <div className="metaList">
            <MetaItem label="Branch" value="main" />
            <MetaItem label="Duration" value={deployment?.duration_ms ? `${(deployment.duration_ms / 1000).toFixed(1)}s` : "-"} />
            <MetaItem label="Log lines" value={String(logs.length)} />
            <MetaItem label="Strategy" value="Rolling" />
          </div>
        </div>
        <div className="card terminalCard">
          <div className="cardHeader compact">
            <span className="cardKicker">Build output</span>
            <span className="softPill">{logs.length} lines</span>
          </div>
          <LogList logs={logs.slice(-9)} />
        </div>
      </div>
    </section>
  );
}

function LogsPanel({
  filteredLogs,
  logFilter,
  setLogFilter
}: {
  filteredLogs: DeploymentLog[];
  logFilter: LogFilter;
  setLogFilter: (filter: LogFilter) => void;
}) {
  const filters: Array<{ key: LogFilter; label: string }> = [
    { key: "all", label: "All" },
    { key: "build", label: "Build" },
    { key: "system", label: "System" },
    { key: "warnings", label: "Warnings" }
  ];

  return (
    <section className="card terminalCard full">
      <div className="cardHeader">
        <div>
          <span className="cardKicker">Runtime logs</span>
          <h3>Live terminal</h3>
        </div>
        <div className="segmented">
          {filters.map((filter) => (
            <button
              className={logFilter === filter.key ? "active" : ""}
              key={filter.key}
              onClick={() => setLogFilter(filter.key)}
            >
              {filter.label}
            </button>
          ))}
        </div>
      </div>
      <LogList logs={filteredLogs} />
    </section>
  );
}

function MetricsPanel({ metrics }: { metrics: ReturnType<typeof useDeploymentMetricsShape> }) {
  return (
    <section className="stack">
      <div className="resourceGrid four">
        <ResourceCard icon={Activity} label="CPU" value={`${metrics.cpu}%`} />
        <ResourceCard icon={Database} label="Memory" value={`${metrics.memory} MB`} />
        <ResourceCard icon={Network} label="Network" value={`${metrics.network} req/min`} />
        <ResourceCard icon={HardDrive} label="Disk" value={`${metrics.disk} GB`} />
      </div>
      <div className="metricsGrid">
        <MetricChart label="CPU usage" value={metrics.cpu} unit="%" />
        <MetricChart label="Memory pressure" value={Math.min(Math.round((metrics.memory / 1024) * 100), 100)} unit="%" />
        <MetricChart label="Deployment progress" value={metrics.progress} unit="%" />
        <MetricChart label="Warning pressure" value={Math.min(metrics.warnings * 14, 100)} unit="%" />
      </div>
    </section>
  );
}

function DomainsPanel({ application, deployedUrl }: { application: Application | null; deployedUrl: string | null }) {
  return (
    <section className="contentGrid">
      <div className="card">
        <div className="cardHeader">
          <div>
            <span className="cardKicker">Domains</span>
            <h3>Routes</h3>
          </div>
          <Globe2 size={18} />
        </div>
        <div className="domainTable">
          <div className="domainRow">
            <div>
              <strong>{application ? `${application.name}.local` : "api.local"}</strong>
              <span>Generated development route</span>
            </div>
            <StatusBadge status={deployedUrl ? "success" : "idle"} label={deployedUrl ? "active" : "pending"} />
            {deployedUrl ? (
              <a href={deployedUrl} target="_blank">
                Open <ExternalLink size={13} />
              </a>
            ) : (
              <span>Waiting</span>
            )}
          </div>
          <div className="domainRow dimmed">
            <div>
              <strong>api.paas-id.dev</strong>
              <span>Custom domain placeholder</span>
            </div>
            <StatusBadge status="idle" label="next phase" />
            <span>DNS required</span>
          </div>
        </div>
      </div>
      <div className="card">
        <div className="cardHeader">
          <div>
            <span className="cardKicker">SSL</span>
            <h3>Certificate status</h3>
          </div>
          <Lock size={18} />
        </div>
        <div className="metaList">
          <MetaItem label="Local HTTP" value="Enabled" />
          <MetaItem label="TLS automation" value="Planned" />
          <MetaItem label="Provider" value="Traefik-compatible" />
          <MetaItem label="Renewal" value="Automatic later" />
        </div>
      </div>
    </section>
  );
}

function EnvironmentPanel({ application }: { application: Application | null }) {
  return (
    <section className="contentGrid">
      <div className="card">
        <div className="cardHeader">
          <div>
            <span className="cardKicker">Build configuration</span>
            <h3>Runtime settings</h3>
          </div>
          <Settings size={18} />
        </div>
        <div className="metaList">
          <MetaItem label="Runtime" value={application?.runtime ?? "go"} />
          <MetaItem label="Build command" value="go build -o server ./cmd/api" />
          <MetaItem label="Start command" value="./server" />
          <MetaItem label="Health check" value="/healthz" />
          <MetaItem label="Internal port" value="8080" />
        </div>
      </div>
      <div className="card">
        <div className="cardHeader">
          <div>
            <span className="cardKicker">Environment</span>
            <h3>Variables</h3>
          </div>
          <KeyRound size={18} />
        </div>
        <div className="envTable">
          <EnvRow name="APP_ENV" value="local" />
          <EnvRow name="PORT" value="8080" />
          <EnvRow name="DATABASE_URL" value="encrypted" secret />
        </div>
      </div>
    </section>
  );
}

function MiniStat({ label, value }: { label: string; value: string }) {
  return (
    <div className="miniStat">
      <span>{label}</span>
      <strong>{value}</strong>
    </div>
  );
}

function MetaItem({ label, value }: { label: string; value: string }) {
  return (
    <div className="metaItem">
      <span>{label}</span>
      <strong>{value}</strong>
    </div>
  );
}

function ResourceCard({ icon: Icon, label, value }: { icon: typeof Activity; label: string; value: string }) {
  return (
    <div className="resourceCard">
      <Icon size={17} />
      <span>{label}</span>
      <strong>{value}</strong>
    </div>
  );
}

function MetricChart({ label, unit, value }: { label: string; unit: string; value: number }) {
  const bars = [28, 42, 37, 55, 49, 63, Math.max(value, 8)];
  return (
    <div className="card metricChart">
      <div className="cardHeader compact">
        <span className="cardKicker">{label}</span>
        <strong>{value}{unit}</strong>
      </div>
      <div className="sparkBars">
        {bars.map((bar, index) => (
          <span key={`${label}-${index}`} style={{ height: `${bar}%` }} />
        ))}
      </div>
    </div>
  );
}

function ProgressRing({ value }: { value: number }) {
  return (
    <div className="progressBlock">
      <div className="progressTrack">
        <div className="progressFill" style={{ width: `${value}%` }} />
      </div>
      <span>{value}% pipeline complete</span>
    </div>
  );
}

function EnvRow({ name, secret, value }: { name: string; secret?: boolean; value: string }) {
  return (
    <div className="envRow">
      <code>{name}</code>
      <span>{secret ? "••••••••••••" : value}</span>
      <small>{secret ? "secret" : "plain"}</small>
    </div>
  );
}

function StatusBadge({ label, status }: { label: string; status: string }) {
  const state = status === "success" || status === "active" ? "success" : status === "failed" || status === "error" ? "danger" : status === "idle" ? "muted" : "warning";
  return <span className={`statusBadge ${state}`}>{label}</span>;
}

function StepIcon({ status }: { status: string }) {
  if (status === "success") return <CheckCircle2 className="successIcon" size={18} />;
  if (status === "failed") return <XCircle className="dangerIcon" size={18} />;
  return <CircleDashed className="pendingIcon" size={18} />;
}

function LogList({ logs }: { logs: DeploymentLog[] }) {
  return (
    <div className="terminal">
      {logs.length === 0 ? (
        <code>$ waiting for deployment logs...</code>
      ) : (
        logs.map((line) => (
          <code className={line.level === "warn" ? "warn" : line.level === "error" ? "error" : ""} key={line.id}>
            <span>{new Date(line.timestamp).toLocaleTimeString("id-ID")}</span>
            <b>{line.source}</b>
            {line.message}
            {typeof line.metadata?.url === "string" ? ` (${line.metadata.url})` : ""}
          </code>
        ))
      )}
    </div>
  );
}

function fallbackSteps(): DeploymentStep[] {
  return ["clone", "build", "test", "deploy", "verify"].map((step, index) => ({
    id: `fallback-${step}`,
    step_order: index + 1,
    step_type: step,
    status: "pending"
  }));
}

function sectionTitle(section: MainSection, tab: AppTab) {
  if (section === "applications") {
    const match = appTabs.find((item) => item.key === tab);
    return match ? match.label : "Application";
  }
  if (section === "monitoring") return "Monitoring";
  return navItems.find((item) => item.key === section)?.label ?? "Dashboard";
}

async function api<T>(
  path: string,
  options: {
    method?: string;
    token?: string;
    body?: unknown;
  } = {}
): Promise<T> {
  const response = await fetch(`${apiBase}${path}`, {
    method: options.method ?? "GET",
    headers: {
      "Content-Type": "application/json",
      ...(options.token ? { Authorization: `Bearer ${options.token}` } : {})
    },
    body: options.body ? JSON.stringify(options.body) : undefined
  });

  const payload = await response.json();
  if (!response.ok) {
    throw new Error(payload.error?.message ?? "API request failed");
  }
  return payload.data as T;
}
