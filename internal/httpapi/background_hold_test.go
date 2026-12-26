package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/accounts"
)

const ownNetworkClient, internetClient = "192.168.1.1:50000", "203.0.113.9:50000"

func from(address string, hidden bool) func(*http.Request) {
	return func(r *http.Request) {
		r.RemoteAddr = address
		if hidden {
			r.Header.Set(controllerBackgroundHeader, "1")
		}
	}
}

func heartbeatFrom(t *testing.T, s *Server, cookie *http.Cookie, tab string, prepare func(*http.Request)) controllerSnapshot {
	t.Helper()
	response := authenticatedControlRequest(s, cookie, http.MethodPost, "/api/controller/heartbeat", tab, `{}`, prepare)
	var snapshot controllerSnapshot
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &snapshot) != nil {
		t.Fatalf("heartbeat: %d %s", response.Code, response.Body.String())
	}
	return snapshot
}

func waitStopped(t *testing.T, s *Server) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for s.currentMotionEngine().Snapshot().Running {
		if time.Now().After(deadline) {
			t.Fatal("motion kept running without a controller")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Switching tabs, covering the browser or locking the screen on your own
// computer must not end a session. Closing the page still does.
func TestHiddenPageOnTheOwnNetworkKeepsItsSession(t *testing.T) {
	s, _, _, cookie := newControllerSessionFixture(t)
	if claimed := heartbeatFrom(t, s, cookie, "test-controller", from(ownNetworkClient, false)); !claimed.Active || !claimed.BackgroundHold {
		t.Fatalf("the page was not told it may keep its session: %+v", claimed)
	}
	startRemoteFixtureMotion(t, s, cookie)
	advance := manualControllerClock(s)
	for range 5 {
		advance(10 * time.Second)
		if held := heartbeatFrom(t, s, cookie, "test-controller", from(ownNetworkClient, true)); !held.Active || held.CommandTicket == "" {
			t.Fatalf("a hidden page lost control: %+v", held)
		}
		s.checkAccessLifetimes()
	}
	if !s.currentMotionEngine().Snapshot().Running || !s.controller.OwnerKeepsHidden(s.controller.Owner()) {
		t.Fatal("the session ended while its page was only hidden")
	}

	advance(controllerLeaseTTL + time.Second)
	s.checkAccessLifetimes()
	waitStopped(t, s)
}

// A page elsewhere and an operator keep the foreground-only rule, whatever
// the page itself claims.
func TestHiddenPageElsewhereStillEndsItsSession(t *testing.T) {
	s, store, admin, cookie := newControllerSessionFixture(t)
	if claimed := heartbeatFrom(t, s, cookie, "test-controller", from(internetClient, false)); !claimed.Active || claimed.BackgroundHold {
		t.Fatalf("a page across the internet was offered the hold: %+v", claimed)
	}
	startRemoteFixtureMotion(t, s, cookie)
	advance := manualControllerClock(s)
	advance(10 * time.Second)
	heartbeatFrom(t, s, cookie, "test-controller", from(internetClient, true))
	advance(6 * time.Second)
	s.checkAccessLifetimes()
	waitStopped(t, s)

	operator, err := store.Create(t.Context(), "operator", "another long passphrase", accounts.RoleOperator)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.GrantControl(t.Context(), admin.ID, operator.ID, time.Hour); err != nil {
		t.Fatal(err)
	}
	token, _, err := store.NewSession(t.Context(), operator.ID)
	if err != nil {
		t.Fatal(err)
	}
	other := testSessionCookie(token)
	if response := authenticatedControlRequest(s, other, http.MethodPost, "/api/controller/takeover", "operator-tab", `{}`, from(ownNetworkClient, false)); response.Code != http.StatusOK {
		t.Fatalf("takeover: %d %s", response.Code, response.Body.String())
	}
	if held := heartbeatFrom(t, s, other, "operator-tab", from(ownNetworkClient, true)); held.BackgroundHold {
		t.Fatal("an operator was offered the hold")
	}
}

func TestHiddenPageCannotClaimControl(t *testing.T) {
	s, _, _, cookie := newControllerSessionFixture(t)
	if claimed := heartbeatFrom(t, s, cookie, "test-controller", from(ownNetworkClient, true)); claimed.Active {
		t.Fatal("a hidden page claimed an idle server")
	}
}

// Opening MagicHandy again and signing in replaces the browser's cookie. The
// tab already in control must keep the session it was running.
func TestSigningInAgainKeepsTheRunningSession(t *testing.T) {
	s, store, _, cookie := newControllerSessionFixture(t)
	claimAuthenticatedController(t, s, cookie)
	startRemoteFixtureMotion(t, s, cookie)
	generation := s.controller.generation

	signIn := func(cookie *http.Cookie, username, password string) *http.Cookie {
		t.Helper()
		response := authenticatedControlRequest(s, cookie, http.MethodPost, "/api/auth/login", "second-tab", `{"username":"`+username+`","password":"`+password+`"}`)
		if response.Code != http.StatusOK {
			t.Fatalf("login: %d %s", response.Code, response.Body.String())
		}
		for _, value := range response.Result().Cookies() {
			if value.Name == loopbackSessionCookieName {
				return value
			}
		}
		t.Fatal("no session cookie")
		return nil
	}
	renewed := signIn(cookie, "owner", "a long review passphrase")
	advance := manualControllerClock(s)
	for range 3 {
		advance(10 * time.Second)
		if held := heartbeatFrom(t, s, renewed, "test-controller", from(ownNetworkClient, false)); !held.Active || held.Generation != generation {
			t.Fatalf("the first tab lost control: %+v", held)
		}
		s.checkAccessLifetimes()
	}
	if !s.currentMotionEngine().Snapshot().Running {
		t.Fatal("signing in again stopped the session")
	}
	// The tab that signed in gains nothing by it.
	if second := heartbeatFrom(t, s, renewed, "second-tab", from(ownNetworkClient, false)); second.Active {
		t.Fatal("the second tab took control silently")
	}

	// Another account in that browser never inherits the session.
	if _, err := store.Create(t.Context(), "someone", "another long passphrase", accounts.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	other := signIn(renewed, "someone", "another long passphrase")
	if held := heartbeatFrom(t, s, other, "test-controller", from(ownNetworkClient, false)); held.Active {
		t.Fatal("another account inherited control")
	}
	advance(controllerLeaseTTL + time.Second)
	s.checkAccessLifetimes()
	waitStopped(t, s)
}

// The person comes back to stopped motion. The app must say that control was
// lost, so an unused device in the list does not take the blame.
func TestLosingControlExplainsTheStop(t *testing.T) {
	s, _, _, cookie := newControllerSessionFixture(t)
	claimAuthenticatedController(t, s, cookie)
	startRemoteFixtureMotion(t, s, cookie)
	advance := manualControllerClock(s)
	advance(controllerLeaseTTL + time.Second)
	s.checkAccessLifetimes()
	waitStopped(t, s)
	deadline := time.Now().Add(3 * time.Second)
	fault := s.motionFaultValue()
	for ; fault == nil && time.Now().Before(deadline); fault = s.motionFaultValue() {
		time.Sleep(5 * time.Millisecond)
	}
	if fault == nil || fault.Kind != motionFaultControlLost || !fault.Active {
		t.Fatalf("the stop was not explained: %+v", fault)
	}
	if state := authenticatedControlRequest(s, cookie, http.MethodGet, "/api/motion/state", "test-controller", ""); !strings.Contains(state.Body.String(), motionFaultControlLost) {
		t.Fatalf("the page is not told: %s", state.Body.String())
	}

	// Taking control again settles it.
	if response := authenticatedControlRequest(s, cookie, http.MethodPost, "/api/controller/takeover", "test-controller", `{}`); response.Code != http.StatusOK {
		t.Fatalf("takeover: %d %s", response.Code, response.Body.String())
	}
	if fault := s.motionFaultValue(); fault == nil || fault.Active {
		t.Fatalf("the explanation outlived the new controller: %+v", fault)
	}

	// Losing control with nothing playing keeps an earlier explanation, and
	// invents none.
	s.showMotionFault(motionFaultView{Kind: "vibrator_disconnected", At: time.Now().UTC().Format(time.RFC3339Nano)})
	s.stopLostController("controller_heartbeat_expired")
	if fault := s.motionFaultValue(); fault == nil || fault.Kind != "vibrator_disconnected" || !fault.Active {
		t.Fatalf("an idle loss replaced the explanation: %+v", fault)
	}
}
