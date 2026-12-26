# ADR 0080: A page on your own network keeps its session while hidden

## Status

Accepted 2026-12-26 at the owner's request to keep sessions active. Amends the
hidden-document rule in [ADR 0029](0029-session-bound-network-control.md) and
decisions 2 and 4 of [ADR 0056](0056-hidden-desktop-acts-for-its-phone.md).
See the [review](../natural-motion-review-2026-12-26.md).

## Context

The owner reported motion stopping while a vibrator sat unused in the device
list. That vibrator could not have done it. The app stops motion itself when
the page in control goes quiet, and two ordinary things make a page go quiet:

- **Hiding it.** A page with accounts enabled stops renewing its 15-second lease
  as soon as it is hidden. Switching tabs, minimizing the browser, covering its
  window or locking the screen therefore stops motion. ADR 0029 chose this for
  control over a network, where a hidden page may mean that nobody is attending.
  The same rule applied to the browser on the computer that runs MagicHandy,
  while an installation without accounts never had it.
- **Signing in again in the same browser.** The new cookie replaces the one the
  controlling tab uses, so that tab's heartbeats no longer match its lease.

The app also gave no reason. The page came back to stopped motion beside a
device marked Not connected, which then took the blame.

## Decision

1. **An administrator's full page on this computer or its private network
   keeps renewing while hidden.** The server decides, per request, from the
   signed-in account and the peer address, and says so with
   `background_hold`. The hidden page then stays awake as it does for a phone:
   replies arrive and speak, and phone commands are carried out. The public
   name of an installation often reaches it through the router, which presents
   itself as a private address, so that case is covered.
2. **Everyone else keeps the foreground-only rule:** a page across the
   internet, an operator with a control permission, and the phone remote. The
   server ignores a hidden heartbeat from them, whatever the page claims.
3. **The lease stays at 15 seconds.** Closing the page, a crash, a frozen tab,
   sleep or a lost network still stops motion, as before. A hidden page can
   keep a session and never claim one.
4. **The live stream drives hidden renewals.** Browsers slow a hidden page's
   timers, some to once a minute. The motion stream sends a message at least
   once a second and is not slowed, so the lease does not need to be longer.
5. **Signing in again in the same browser keeps the running session.** When
   both logins are valid and name the same account, the live lease moves to the
   new login. Only the tab that already held control keeps it.
6. **A stop caused by lost control explains itself.** Chat, Now playing and
   notifications say that the page in control was closed, hidden or
   disconnected, or that its sign-in ended. An earlier device fault stays the
   explanation when nothing was playing.

## Consequences

- Hiding the page is no longer a way to stop motion on your own computer.
  Stop, Esc, the phone remote and the device's own buttons are unchanged.
- The login's idle and absolute limits still bound an unattended session.
- A hidden page keeps its foreground traffic: one heartbeat and one state
  request every two seconds, and one motion stream.
- A tunnel or proxy that presents every visitor as a private address also
  extends the hold to administrators beyond it. `scope: lan` already has the
  same limitation.
- Browser Bluetooth still disconnects when its page is hidden, because that
  page runs the device link.

## Validation

Go tests cover renewal while hidden, the unchanged Stop once the page goes
quiet, refusal for internet and operator pages, no claim from a hidden page,
the repeated sign-in, another account in the same browser, and the explanation.
Frontend tests cover the hidden cadence with working and with withheld timers,
and a page that comes to the front before it is enabled.
In Firefox 162, v1.4.0 stopped 14 seconds after its tab was hidden. The new
build was still playing after 8 minutes in Firefox and in Chrome, renewing at
most 2.1 seconds apart, and stopped 14 to 15 seconds after the tab was closed.
Those runs used isolated data and simulated motion.
