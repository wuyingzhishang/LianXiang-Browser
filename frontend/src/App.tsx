import { Suspense, useEffect, useRef, useState } from "react";
import { BrowserRouter as Router } from "react-router-dom";
import { ThemeProvider } from "./shared/theme";
import { Layout } from "./shared/layout";
import { ToastContainer, Modal, Button, Loading, toast } from "./shared/components";
import { resetFailedClosePreference, resolveCloseAction, saveClosePreference, useClosePreference, type CloseAction } from './modules/settings/closePreference';
import { useAppUpdate } from './modules/settings/appUpdate';
import { AlertCircle, PanelBottomClose, LogOut, Power } from "lucide-react";
import { AppRoutes } from "./routes/AppRoutes";
import { lazyNamed } from "./routes/lazyNamed";
import { useNotificationStore } from "./store/notificationStore";
import { useBackupStore } from "./store/backupStore";
import { installDesktopOperationLogger } from "./utils/desktopOperationLogger";
import { useAppUpdateMonitor } from "./modules/settings/hooks/useAppUpdateMonitor";
import {
  EventsOn,
  invokeDesktop,
  WindowHide,
} from './desktop';

const QuickLaunchModal = lazyNamed(
  () => import("./modules/browser/components/QuickLaunchModal"),
  "QuickLaunchModal",
);

function useDesktopNotifications() {
  const addNotification = useNotificationStore((s) => s.addNotification);

  useEffect(() => {
    const offCrashed = EventsOn(
      "browser:instance:crashed",
      (data: { profileId: string; profileName: string; error: string }) => {
        const action = data.profileId
          ? {
              type: "navigate" as const,
              label: "查看实例",
              path: `/browser/detail/${encodeURIComponent(data.profileId)}`,
            }
          : undefined;
        addNotification({
          type: "error",
          title: "实例异常退出",
          message: `「${data.profileName || data.profileId}」意外崩溃：${data.error}`,
          source: "runtime",
          dedupeKey: `browser:instance:crashed:${data.profileId}`,
          persistent: true,
          action,
        });
      },
    );

    const offBridgeFailed = EventsOn(
      "proxy:bridge:failed",
      (data: { profileId: string; profileName: string; error: string }) => {
        const action = data.profileId
          ? {
              type: "navigate" as const,
              label: "查看实例",
              path: `/browser/detail/${encodeURIComponent(data.profileId)}`,
            }
          : undefined;
        toast.warning(`「${data.profileName || data.profileId}」代理桥接失败：${data.error}`, 8_000, {
          title: "代理桥接失败",
          source: "runtime",
          dedupeKey: `proxy:bridge:failed:${data.profileId}`,
          persistent: true,
          action,
        });
      },
    );

    const offBridgeDied = EventsOn(
      "proxy:bridge:died",
      (data: { key: string; error: string; proxyIds?: string[]; profileIds?: string[] }) => {
        const proxyIds = data.proxyIds?.filter(Boolean) || [];
        const profileIds = data.profileIds?.filter(Boolean) || [];
        const target = proxyIds.length > 0 ? proxyIds.join("、") : data.key;
        const profileHint = profileIds.length > 0 ? `，影响实例 ${profileIds.join("、")}` : "";
        addNotification({
          type: "warning",
          title: "连接池节点失效",
          message: `代理节点 ${target} 连接中断${profileHint}，相关实例可能无法访问网络`,
          source: "runtime",
          dedupeKey: `proxy:bridge:died:${data.key}`,
          persistent: true,
          action: {
            type: "navigate",
            label: "查看代理池",
            path: "/browser/proxy-pool",
          },
        });
      },
    );

    return () => {
      offCrashed?.();
      offBridgeFailed?.();
      offBridgeDied?.();
    };
  }, [addNotification]);
}

function useGlobalErrorNotifications() {
  const addNotification = useNotificationStore((s) => s.addNotification);

  useEffect(() => {
    const toMessage = (value: unknown) => {
      if (value instanceof Error) return value.message || String(value);
      if (typeof value === "string") return value;
      try {
        return JSON.stringify(value);
      } catch {
        return String(value);
      }
    };

    const handleError = (event: ErrorEvent) => {
      const message = event.message || toMessage(event.error) || "未知脚本错误";
      addNotification({
        type: "error",
        title: "前端异常",
        message,
        source: "frontend",
        dedupeKey: `frontend:error:${message.slice(0, 160)}`,
        persistent: true,
      });
    };

    const handleUnhandledRejection = (event: PromiseRejectionEvent) => {
      const message = toMessage(event.reason) || "未知 Promise 异常";
      addNotification({
        type: "error",
        title: "未处理异步异常",
        message,
        source: "frontend",
        dedupeKey: `frontend:rejection:${message.slice(0, 160)}`,
        persistent: true,
      });
    };

    window.addEventListener("error", handleError);
    window.addEventListener("unhandledrejection", handleUnhandledRejection);
    return () => {
      window.removeEventListener("error", handleError);
      window.removeEventListener("unhandledrejection", handleUnhandledRejection);
    };
  }, [addNotification]);
}

function CloseConfirmModal() {
  const [open, setOpen] = useState(false);
  const [remember, setRemember] = useState(false);
  const [quittingAction, setQuittingAction] = useState<CloseAction | null>(null);
  const contentRef = useRef<HTMLDivElement>(null);
  const choiceMode = remember ? 'remember' : 'once';
  const quitRequestedRef = useRef(false);
  const importInProgress = useBackupStore((s) => s.importInProgress);
  const importProgress = useBackupStore((s) => s.importProgress);
  const importMessage = useBackupStore((s) => s.importMessage);
  const quitting = quittingAction !== null;

  useEffect(() => {
    // Only the Windows tray flow emits this event. Read current store state
    // even when an import has started before React has rendered its progress.
    return EventsOn("app:request-close", () => {
      if (quitRequestedRef.current) return;
      const phase = useAppUpdate.getState().phase;
      if (phase === 'downloading' || phase === 'restarting') {
        toast.info('正在更新，请等待更新完成');
        return;
      }
      const action = resolveCloseAction(useClosePreference.getState().action, useBackupStore.getState().importInProgress);
      if (action === 'ask') {
        setRemember(false);
        setOpen(true);
      } else void executeClose(action, 'auto');
    });
  }, []);

  const closeModal = () => {
    if (quitRequestedRef.current) return;
    setOpen(false);
  };

  useEffect(() => {
    if (!open) return;
    // Keep focus and key events inside this modal's portal, including its backdrop.
    const panel = contentRef.current?.closest('[role="dialog"]')?.parentElement;
    if (!panel) return;
    const previous = document.activeElement;
    panel.tabIndex = -1;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.isComposing) return;
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        closeModal();
      } else if (event.key === 'Tab') {
        const controls = panel.querySelectorAll<HTMLElement>('button:enabled, input:enabled');
        const first = controls[0];
        const last = controls[controls.length - 1];
        if (!first || event.target === panel || event.target === (event.shiftKey ? first : last)) {
          event.preventDefault();
          (event.shiftKey ? last : first)?.focus();
        }
      }
    };
    panel.addEventListener('keydown', onKeyDown);
    return () => {
      panel.removeEventListener('keydown', onKeyDown);
      if (previous instanceof HTMLElement && panel.contains(document.activeElement)) previous.focus();
      panel.removeAttribute('tabindex');
    };
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const dialog = contentRef.current?.closest('[role="dialog"]');
    const cancel = dialog?.querySelector<HTMLButtonElement>('button:enabled');
    (cancel ?? dialog?.parentElement)?.focus();
  }, [open, quitting]);

  const executeClose = async (action: CloseAction, mode: 'auto' | 'remember' | 'once' = 'once') => {
    if (quitRequestedRef.current) return;
    if (mode === 'remember' && !saveClosePreference(action)) {
      toast.error('无法保存关闭偏好，请取消勾选后重试');
      return;
    }
    quitRequestedRef.current = true;
    setQuittingAction(action);
    try {
      if (action === 'tray') {
        await WindowHide();
        setOpen(false);
        setQuittingAction(null);
        quitRequestedRef.current = false;
        return;
      }
      setOpen(true);
      // The backend acknowledges immediately and closes after cleanup completes.
      await invokeDesktop(action === "app-only" ? "QuitAppOnly" : "ForceQuit");
    } catch (error) {
      console.error("Close request failed", error);
      quitRequestedRef.current = false;
      setQuittingAction(null);
      setRemember(false);
      setOpen(true);
      const message = action === 'tray' ? '最小化到托盘失败' : '退出请求失败';
      const reset = mode === 'once' ? 'unchanged' : resetFailedClosePreference(action);
      if (reset === 'unchanged') {
        toast.error(`${message}，请重新选择`);
      } else if (reset === 'saved') {
        toast.error(`${message}，已恢复每次询问`);
      } else {
        toast.error(`${message}，已临时恢复每次询问，请在设置中重试保存`);
      }
    }
  };

  return (
    <Modal
      open={open}
      onClose={closeModal}
      title={quittingAction === 'tray' ? '正在隐藏窗口' : quitting ? "正在退出" : "关闭应用确认"}
      width={importInProgress ? "360px" : "420px"}
      closable={!quitting}
    >
      <div ref={contentRef} className="flex flex-col items-center pt-1 pb-2">
        {importInProgress && <AlertCircle aria-hidden="true" className="mb-3 h-8 w-8 text-[var(--color-warning)]" />}
        {importInProgress && !quitting && (
          <h3 className="text-lg font-medium text-[var(--color-text-primary)] mb-2">
            正在导入备份，是否关闭？
          </h3>
        )}
        {quitting ? (
          <p role="status" className="mb-6 text-sm text-center text-[var(--color-text-secondary)]">
            {quittingAction === 'tray' ? '正在最小化到托盘…' :
              quittingAction === "app-only" ? "正在退出应用，保留浏览器实例…" : "正在关闭浏览器与后台服务…"}
          </p>
        ) : importInProgress ? (
          <p className="text-sm text-[var(--color-text-secondary)] text-center mb-6">
            当前正在导入备份
            {importProgress > 0 ? `（${importProgress}%）` : ""}。
            <br />
            {importMessage || "强制关闭会中断本次导入，是否仍要关闭应用？"}
          </p>
        ) : (
          <p className="mb-6 text-sm text-center text-[var(--color-text-secondary)]">
            仅退出应用时，已打开的浏览器会继续运行。
          </p>
        )}

        <div
          className={`w-full ${importInProgress ? "flex gap-3" : "flex flex-col gap-2"}`}
        >
          {importInProgress ? (
            <>
              <Button
                variant="secondary"
                className="flex-1"
                onClick={closeModal}
                disabled={quitting}
              >
                继续导入
              </Button>
              <Button
                variant="danger"
                className="flex-1"
                onClick={() => void executeClose('app-and-browser')}
                disabled={quitting}
                loading={quittingAction === "app-and-browser"}
              >
                仍要关闭
              </Button>
            </>
          ) : (
            <>
              <Button variant="secondary" className="w-full !h-11" disabled={quitting}
                onClick={() => void executeClose('tray', choiceMode)}>
                <PanelBottomClose aria-hidden="true" size={16} />最小化到托盘
              </Button>
              <Button className="w-full !h-11" disabled={quitting} loading={quittingAction === 'app-only'}
                onClick={() => void executeClose('app-only', choiceMode)}>
                {!quitting && <LogOut aria-hidden="true" size={16} />}仅退出应用
              </Button>
              <Button variant="danger" className="w-full !h-11" disabled={quitting} loading={quittingAction === 'app-and-browser'}
                onClick={() => void executeClose('app-and-browser', choiceMode)}>
                {!quitting && <Power aria-hidden="true" size={16} />}退出应用与浏览器
              </Button>
              <label className="mt-2 flex cursor-pointer items-center gap-2 text-sm text-[var(--color-text-secondary)]">
                <input type="checkbox" className="h-4 w-4 accent-[var(--color-accent)]" checked={remember}
                  disabled={quitting} onChange={event => setRemember(event.target.checked)} />
                记住本次选择，下次不再询问
              </label>
              <p className="pl-6 text-xs text-[var(--color-text-secondary)]">可在设置的「外观与窗口」中修改。</p>
            </>
          )}
        </div>
      </div>
    </Modal>
  );
}

function App() {
  useEffect(() => {
    installDesktopOperationLogger();
  }, []);
  useDesktopNotifications();
  useGlobalErrorNotifications();
  useAppUpdateMonitor();
  const [quickLaunchOpen, setQuickLaunchOpen] = useState(false);
  const routeFallback = (
    <div className="flex min-h-[240px] items-center justify-center py-10">
      <Loading text="页面加载中..." />
    </div>
  );

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.isComposing) return;
      if (!(event.ctrlKey || event.metaKey)) return;
      if (event.key.toLowerCase() !== "k") return;
      event.preventDefault();
      setQuickLaunchOpen((prev) => !prev);
    };

    window.addEventListener("keydown", onKeyDown);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
    };
  }, []);

  return (
    <ThemeProvider>
      <Router>
        <Layout>
          <Suspense fallback={routeFallback}>
            <AppRoutes />
          </Suspense>
        </Layout>
        <ToastContainer />
        <CloseConfirmModal />
        <Suspense fallback={null}>
          {quickLaunchOpen ? (
            <QuickLaunchModal
              open={quickLaunchOpen}
              onClose={() => setQuickLaunchOpen(false)}
            />
          ) : null}
        </Suspense>
      </Router>
    </ThemeProvider>
  );
}

export default App;
