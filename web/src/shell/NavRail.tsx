import { useEffect, useRef } from "react";
import { t, translateKnown } from "../i18n";
// Permanent left navigation rail: product identity, page links, and the pinned
// Stop footer. The rail is present on every route (docs/ui-navigation-redesign.md).
import { useAppState, useHashRoute } from "../state/app-state";
import { ChatIcon, LibraryIcon, ModesIcon, PersonaIcon, RemoteIcon, SettingsIcon, VideoIcon } from "./icons";
import { StopButton } from "./StopButton";
import { EdgeButton } from "./EdgeButton";
import {LAB_BASE,LabsNavLink} from "@labs";
import { BrandMark } from "../brand/BrandMark";

// Personas sits second, directly under Chat: a persona is chat furniture, closer
// to the conversation than the content libraries are (docs/persona-page.md §5.1).
const LINKS = [
  { base: "chat", href: "#/chat", label: "Chat", Icon: ChatIcon },
  { base: "personas", href: "#/personas", label: "Personas", Icon: PersonaIcon },
  { base: "modes", href: "#/modes", label: "Preset modes", Icon: ModesIcon },
  { base: "library", href: "#/library", label: "Pattern library", Icon: LibraryIcon },
  { base: "videos", href: "#/videos", label: "Videos", Icon: VideoIcon },
  { base: "remote", href: "#/remote", label: "Remote", Icon: RemoteIcon },
  { base: "settings", href: "#/settings", label: "Settings", Icon: SettingsIcon },
] as const;

export function routeBase(hash: string): string {
  const candidate = hash.replace(/^#\/?/, "").split("/")[0] || "chat";
  if (candidate === "setup") return "setup";
  if (candidate === LAB_BASE) return candidate;
  return LINKS.some((link) => link.base === candidate) ? candidate : "chat";
}

export function NavRail({ authenticationLocked = false, remoteURL }: { authenticationLocked?: boolean; remoteURL?: string }) {
  const rail = useRef<HTMLElement>(null);
  useEffect(() => {
    const nav = rail.current;
    const shell = nav?.parentElement;
    if (!nav || !shell || typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(() => shell.style.setProperty("--nav-footer-height", `${nav.offsetHeight}px`));
    observer.observe(nav);
    return () => {
      observer.disconnect();
      shell.style.removeProperty("--nav-footer-height");
    };
  }, []);
  const active = routeBase(useHashRoute());
  const { state } = useAppState();
  return (
    <nav ref={rail} className="nav-rail" aria-label={t("Primary navigation")}>
      <div className="nav-brand">
        <span className="nav-brand-mark"><BrandMark /></span>
        <span className="nav-brand-copy">
          <span className="nav-brand-name">{t("MagicHandy")}</span>
          <span className="nav-brand-context">{authenticationLocked ? t("sign-in required") : t("local")}</span>
        </span>
      </div>
      {!authenticationLocked && <div className="nav-links">
        {LINKS.filter(l => l.base !== "remote" || (remoteURL && state?.settings?.ui?.show_remote_navigation !== false)).map((l) => (
          <a key={l.base} className="nav-link" href={l.base === "remote" ? remoteURL : l.href} target={l.base === "remote" ? "_blank" : undefined} rel={l.base === "remote" ? "noreferrer" : undefined} aria-label={translateKnown(l.label)} aria-current={active === l.base ? "page" : undefined}>
            <span className="icon"><l.Icon /></span>
            <span className="label">{translateKnown(l.label)}</span>
          </a>
        ))}
        <LabsNavLink active={active} enabled={Boolean(state?.labs_enabled)} />
      </div>}
      <div className="nav-spacer" />
      {!authenticationLocked && <EdgeButton />}
      <StopButton className="nav-stop" />
    </nav>
  );
}
