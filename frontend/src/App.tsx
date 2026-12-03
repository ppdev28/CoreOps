import {
  useState,
  useEffect,
  useCallback,
  useRef,
  useSyncExternalStore,
  lazy,
  Suspense,
  type ComponentType,
} from "react";
import { Capacitor } from "@capacitor/core";
import { T } from "./lib/tokens";
import { getSession, subscribeSession, type AuthUser } from "./lib/auth";
import LoginView from "./views/LoginView";
import type { ServerFile } from "./lib/files";
import type { View, ToastType, ConfirmDialog, Toast } from "./lib/types";
import { ToastStack, ConfirmDialogModal } from "./components/ui";
import { Sidebar, Header, CommandPalette } from "./components/shell";
import { NativeControlCenter } from "./components/PowerControls";

// Views are loaded on demand so the first paint does not ship every screen.
const lazyView = <C extends ComponentType<any>>(
  load: () => Promise<{ default: C }>,
) => lazy(load);
const RealDashboardView = lazyView(() => import("./views/DashboardView"));
const ContainersView = lazyView(
  () => import("./features/containers/ContainersView"),
);
const KubernetesView = lazyView(() => import("./views/KubernetesView"));
const ContainerDetail = lazyView(
  () => import("./features/containers/ContainerDetail"),
);
const HostView = lazyView(() => import("./views/HostView"));
const ApplicationsView = lazyView(() => import("./views/ApplicationsView"));
const ServicesView = lazyView(() => import("./views/ServicesView"));
const StorageView = lazyView(() => import("./views/StorageView"));
const FileExplorerView = lazyView(() => import("./views/FileExplorerView"));
const SharesView = lazyView(() => import("./views/SharesView"));
const NetworkView = lazyView(() => import("./views/NetworkView"));
const VirtualMachinesView = lazyView(
  () => import("./views/VirtualMachinesView"),
);
const ObservabilityView = lazyView(
  () => import("./features/observability/ObservabilityView"),
);
const MonitoringView = lazyView(() => import("./views/MonitoringView"));
const LogsView = lazyView(() => import("./views/LogsView"));
const TerminalView = lazyView(() => import("./views/TerminalView"));
const SecurityView = lazyView(() => import("./views/SecurityView"));
const UpdatesView = lazyView(() => import("./views/UpdatesView"));
const SettingsView = lazyView(() => import("./views/SettingsView"));
import { loadWebSettings, subscribeWebSettings } from "./lib/webSettings";
import type { ContainerTerminalRequest } from "./views/TerminalView";

function viewFromURL() {
  const view = new URLSearchParams(location.search).get("view");
  return view === "observability" || view === "shares" ? view : undefined;
}

function AppShell({ user }: { user: AuthUser }) {
  // The Android shell owns the top bar and drawer when running inside Capacitor.
  // Keep the existing React shell for the browser/PWA so the web app is unchanged.
  const isNative = Capacitor.isNativePlatform();
  const [view, setView] = useState<View>(() => viewFromURL() ?? "dashboard"),
    [filesVisited, setFilesVisited] = useState(false),
    [collapsed, setCollapsed] = useState(
      () =>
        window.matchMedia("(min-width: 768px) and (max-width: 1150px)").matches,
    ),
    [mobileOpen, setMobileOpen] = useState(false),
    [showCmd, setShowCmd] = useState(false),
    [toasts, setToasts] = useState<Toast[]>([]),
    [confirm, setConfirm] = useState<ConfirmDialog | null>(null),
    [settings, setSettings] = useState(loadWebSettings),
    [selectedContainerId, setSelectedContainerId] = useState<string | null>(
      null,
    );
  useEffect(() => subscribeWebSettings(setSettings), []);
  useEffect(() => {
    const media = window.matchMedia(
      "(min-width: 768px) and (max-width: 1150px)",
    );
    const changed = () => setCollapsed(media.matches);
    media.addEventListener("change", changed);
    return () => media.removeEventListener("change", changed);
  }, []);
  const [shareFile, setShareFile] = useState<ServerFile | null>(null);
  const [logContainerId, setLogContainerId] = useState<string | null>(null);
  const [terminalOpened, setTerminalOpened] = useState(false);
  const [containerTerminal, setContainerTerminal] =
    useState<ContainerTerminalRequest | null>(null);
  const terminalRequestId = useRef(0);
  const terminalRequestHandled = useCallback(
    () => setContainerTerminal(null),
    [],
  );
  useEffect(() => {
    if (view === "terminal") setTerminalOpened(true);
  }, [view]);
  useEffect(() => {
    history.replaceState(
      {
        coreopsView: viewFromURL() ?? "dashboard",
      },
      "",
      location.href,
    );
    const handler = () =>
      setView(
        viewFromURL() ?? ((history.state?.coreopsView || "dashboard") as View),
      );
    window.addEventListener("popstate", handler);
    return () => window.removeEventListener("popstate", handler);
  }, []);
  const playNotificationSound = useCallback(() => {
    try {
      const AudioContextClass =
        window.AudioContext || (window as any).webkitAudioContext;
      if (!AudioContextClass) return;
      const ctx = new AudioContextClass();
      const osc = ctx.createOscillator();
      const gain = ctx.createGain();
      osc.type = "sine";
      osc.frequency.value = 880;
      gain.gain.value = 0.035;
      osc.connect(gain);
      gain.connect(ctx.destination);
      osc.start();
      osc.stop(ctx.currentTime + 0.08);
      osc.addEventListener("ended", () => void ctx.close());
    } catch {}
  }, []);
  const addToast = useCallback(
    (message: string, type: ToastType = "info") => {
      if (!settings.notifications) return;
      const id = Math.random().toString(36).slice(2);
      setToasts((prev) => [...prev, { id, message, type }]);
      if (settings.sound) playNotificationSound();
      setTimeout(
        () => setToasts((prev) => prev.filter((t) => t.id !== id)),
        3800,
      );
    },
    [settings.notifications, settings.sound, playNotificationSound],
  );
  const removeToast = useCallback(
    (id: string) => setToasts((prev) => prev.filter((t) => t.id !== id)),
    [],
  );
  const navigate = useCallback((v: View, file: ServerFile | null = null) => {
    if (v === "shares") setShareFile(file);
    if (v === "files") setFilesVisited(true);
    if (v === "logs") setLogContainerId(null);
    const url = new URL(location.href);
    if (v === "observability" || v === "shares")
      url.searchParams.set("view", v);
    else url.searchParams.delete("view");
    history.pushState({ coreopsView: v }, "", url);
    setView(v);
    setMobileOpen(false);
  }, []);
  const openContainerLogs = useCallback((id: string) => {
    setLogContainerId(id);
    setView("logs");
    setMobileOpen(false);
  }, []);
  const openContainerTerminal = useCallback(
    (id: string, name: string) => {
      if (user.role !== "admin") return;
      setContainerTerminal({
        requestId: ++terminalRequestId.current,
        containerId: id,
        name,
      });
      navigate("terminal");
    },
    [navigate, user.role],
  );
  const openContainerDetail = useCallback((id: string) => {
    setSelectedContainerId(id);
    setView("container-detail");
    setMobileOpen(false);
  }, []);
  useEffect(() => {
    const handleNativeNavigation = (event: Event) => {
      const view = (event as CustomEvent<{ view?: View }>).detail?.view;
      if (!view) return;
      navigate(view);
    };

    window.addEventListener("coreops-native-navigate", handleNativeNavigation);
    return () =>
      window.removeEventListener(
        "coreops-native-navigate",
        handleNativeNavigation,
      );
  }, [navigate]);
  useEffect(() => {
    const h = (e: KeyboardEvent) => {
      if (
        e.target instanceof Element &&
        e.target.closest("[data-terminal-input]")
      )
        return;
      if (
        (e.metaKey || e.ctrlKey) &&
        e.key.toLowerCase() === "k" &&
        settings.shortcuts
      ) {
        e.preventDefault();
        setShowCmd((v) => !v);
      }
      if (e.key === "Escape") setShowCmd(false);
    };
    window.addEventListener("keydown", h);
    return () => window.removeEventListener("keydown", h);
  }, [settings.shortcuts]);
  const requestConfirm = useCallback(
    (dialog: ConfirmDialog) => {
      if (settings.confirmDestructive || dialog.requireConfirmation)
        setConfirm(dialog);
      else dialog.onConfirm();
    },
    [settings.confirmDestructive],
  );
  const shell = { addToast, onConfirm: requestConfirm };
  return (
    <>
      {isNative && <NativeControlCenter />}
      <style>{`@keyframes pulse{0%,100%{opacity:1}50%{opacity:.4}}@keyframes fadeIn{from{opacity:0}to{opacity:1}}@keyframes slideUp{from{opacity:0;transform:translateY(6px)}to{opacity:1;transform:translateY(0)}}@keyframes slideDown{from{opacity:0;transform:translateY(-4px)}to{opacity:1;transform:translateY(0)}}@keyframes toastIn{from{opacity:0;transform:translateX(16px)}to{opacity:1;transform:translateX(0)}}.anim-slide-down{animation:slideDown 140ms ease}.anim-toast-in{animation:toastIn 160ms ease}.pulse{animation:pulse 2s infinite}.cmd-backdrop{position:fixed;inset:0;z-index:999;background:rgba(0,0,0,.65);backdrop-filter:blur(3px);display:flex;align-items:flex-start;justify-content:center;padding-top:72px;animation:fadeIn 100ms ease}.toast-stack{position:fixed;bottom:20px;right:20px;display:flex;flex-direction:column;gap:8px;z-index:1001;pointer-events:none}@media(max-width:900px){.sidebar-desktop{display:none!important}.mobile-menu-btn{display:flex!important}.dash-metrics{grid-template-columns:repeat(2,1fr)!important}.dash-charts{grid-template-columns:1fr!important}.dash-bottom{grid-template-columns:1fr!important}.host-stats{grid-template-columns:1fr!important}.host-grid{grid-template-columns:1fr!important}}`}</style>
      <div
        className="app-workspace"
        data-view={view}
        style={{
          display: "flex",
          height: "100dvh",
          background: T.bg,
          overflow: "hidden",
        }}
      >
        {showCmd && (
          <CommandPalette
            canShare={user.role === "admin"}
            onClose={() => setShowCmd(false)}
            onNavigate={(v) => {
              navigate(v);
              setShowCmd(false);
            }}
          />
        )}
        {confirm && (
          <ConfirmDialogModal
            dialog={confirm}
            onClose={() => setConfirm(null)}
          />
        )}
        <ToastStack toasts={toasts} onRemove={removeToast} />
        {!isNative && (
          <>
            <div
              className="sidebar-desktop"
              style={{ flexShrink: 0, position: "relative" }}
            >
              <Sidebar
                canShare={user.role === "admin"}
                view={view}
                onNavigate={navigate}
                collapsed={collapsed}
                onToggle={() => setCollapsed((v) => !v)}
              />
            </div>
            {mobileOpen && (
              <>
                <div
                  onClick={() => setMobileOpen(false)}
                  style={{
                    position: "fixed",
                    inset: 0,
                    background: "rgba(0,0,0,.55)",
                    zIndex: 100,
                  }}
                />
                <div
                  style={{
                    position: "fixed",
                    left: 0,
                    top: 0,
                    height: "100%",
                    zIndex: 101,
                    display: "flex",
                  }}
                >
                  <Sidebar
                    canShare={user.role === "admin"}
                    view={view}
                    onNavigate={navigate}
                    collapsed={false}
                    onToggle={() => setMobileOpen(false)}
                  />
                </div>
              </>
            )}
          </>
        )}
        <div
          style={{
            flex: 1,
            display: "flex",
            flexDirection: "column",
            overflow: "hidden",
            minWidth: 0,
          }}
        >
          {!isNative && (
            <Header
              dashboard
              user={user}
              onCmd={() => setShowCmd(true)}
              onMenuToggle={() => setMobileOpen((v) => !v)}
            />
          )}
          <main
            className={`coreops-main ${view === "terminal" ? "terminal-main" : ""}`}
            style={{
              flex: 1,
              overflowY:
                view === "terminal" || view === "logs" ? "hidden" : "auto",
              display: "flex",
              flexDirection: "column",
              minHeight: 0,
              padding: view === "terminal" || view === "logs" ? 0 : undefined,
            }}
          >
            <section
              className={`coreops-screen ${view === "terminal" ? "terminal-screen" : view === "logs" ? "logs-screen" : ""}`}
              data-screen={view}
            >
              <Suspense
                fallback={
                  <div
                    data-screen-loading
                    style={{ padding: 24, fontSize: 12, color: T.textDim }}
                  >
                    Loading…
                  </div>
                }
              >
                {view === "dashboard" && (
                  <RealDashboardView
                    onNavigate={navigate}
                    onDetail={openContainerDetail}
                    addToast={addToast}
                  />
                )}{" "}
                {view === "host" && <HostView />}{" "}
                {view === "kubernetes" && (
                  <Suspense
                    fallback={
                      <div data-screen-loading>Loading Kubernetes…</div>
                    }
                  >
                    <KubernetesView />
                  </Suspense>
                )}{" "}
                {view === "containers" && (
                  <ContainersView
                    onDetail={openContainerDetail}
                    onLogs={openContainerLogs}
                    onTerminal={openContainerTerminal}
                    {...shell}
                  />
                )}{" "}
                {view === "container-detail" && selectedContainerId && (
                  <ContainerDetail
                    containerId={selectedContainerId}
                    onLogs={openContainerLogs}
                    onTerminal={openContainerTerminal}
                    onBack={() => navigate("containers")}
                    {...shell}
                  />
                )}{" "}
                {view === "applications" && (
                  <ApplicationsView
                    {...shell}
                    renderContainer={(id, application, onBack) => (
                      <Suspense
                        fallback={
                          <div data-screen-loading>Loading container…</div>
                        }
                      >
                        <ContainerDetail
                          key={id}
                          containerId={id}
                          backLabel={application}
                          onBack={onBack}
                          onLogs={openContainerLogs}
                          onTerminal={openContainerTerminal}
                          {...shell}
                        />
                      </Suspense>
                    )}
                  />
                )}{" "}
                {view === "services" && <ServicesView {...shell} />}{" "}
                {view === "storage" && (
                  <StorageView {...shell} canAnalyze={user.role === "admin"} />
                )}{" "}
                {view === "shares" &&
                  (user.role === "admin" ? (
                    <SharesView
                      initialFile={shareFile}
                      onConfirm={setConfirm}
                    />
                  ) : (
                    <p role="status" style={{ padding: 24 }}>
                      Administrator access is required to manage public file
                      links.
                    </p>
                  ))}
                {view === "network" && <NetworkView />}{" "}
                {view === "virtual-machines" && (
                  <VirtualMachinesView addToast={addToast} />
                )}{" "}
                {view === "observability" && <ObservabilityView />}
                {view === "monitoring" && (
                  <MonitoringView
                    canInspectProcesses={user.role !== "viewer"}
                  />
                )}{" "}
                {view === "logs" && (
                  <Suspense
                    fallback={
                      <div data-screen-loading style={{ padding: 24 }}>
                        Loading logs…
                      </div>
                    }
                  >
                    <LogsView initialContainerId={logContainerId} />
                  </Suspense>
                )}{" "}
                {view === "security" && <SecurityView {...shell} />}{" "}
                {view === "updates" && <UpdatesView {...shell} />}{" "}
                {view === "settings" && <SettingsView addToast={addToast} />}
              </Suspense>
              {/* Keep persistent workspaces outside route-level suspension. */}
              {filesVisited && (
                <Suspense
                  fallback={
                    <div
                      data-screen-loading
                      style={{ padding: 24, fontSize: 12, color: T.textDim }}
                    >
                      Loading…
                    </div>
                  }
                >
                  <FileExplorerView
                    active={view === "files"}
                    onShare={
                      !isNative ? (file) => navigate("shares", file) : undefined
                    }
                    onConfirm={setConfirm}
                  />
                </Suspense>
              )}{" "}
              <Suspense
                fallback={
                  view === "terminal" ? (
                    <div data-screen-loading style={{ padding: 24 }}>
                      Loading terminal…
                    </div>
                  ) : null
                }
              >
                {(terminalOpened || view === "terminal") && (
                  <TerminalView
                    visible={view === "terminal"}
                    containerRequest={containerTerminal}
                    onRequestHandled={terminalRequestHandled}
                  />
                )}{" "}
              </Suspense>
            </section>
          </main>
        </div>
      </div>
    </>
  );
}

export default function App() {
  const session = useSyncExternalStore(subscribeSession, getSession);
  if (!session) return <LoginView />;
  return <AppShell user={session.user} />;
}
