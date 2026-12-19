package api

import (
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/JusJos/callback/internal/store"
)

// Callback has one owner. Passkeys only: nothing to leak, nothing to phish.
type owner struct{ creds []webauthn.Credential }

var ownerID = []byte("callback-owner")

func (owner) WebAuthnID() []byte                           { return ownerID }
func (owner) WebAuthnName() string                         { return "you" }
func (owner) WebAuthnDisplayName() string                  { return "Callback" }
func (o owner) WebAuthnCredentials() []webauthn.Credential { return o.creds }

func (s *Server) owner(r *http.Request) (owner, error) {
	keys, err := s.st.Passkeys(r.Context())
	if err != nil {
		return owner{}, err
	}
	var o owner
	for _, k := range keys {
		var c webauthn.Credential
		if json.Unmarshal([]byte(k.Data), &c) == nil {
			o.creds = append(o.creds, c)
		}
	}
	return o, nil
}

// A sign-in or set-up in progress: the server's half, kept for 5 minutes under a random cookie.
type ceremony struct {
	data    webauthn.SessionData
	kind    string
	expires time.Time
}

const ceremonyCookie = "cb_ceremony"

func (s *Server) keepCeremony(w http.ResponseWriter, kind string, data *webauthn.SessionData) {
	id, _ := store.NewSecret()
	s.mu.Lock()
	now := time.Now()
	for k, c := range s.ceremony {
		if now.After(c.expires) {
			delete(s.ceremony, k)
		}
	}
	s.ceremony[id] = ceremony{*data, kind, now.Add(5 * time.Minute)}
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: ceremonyCookie, Value: id, Path: "/api/auth/", HttpOnly: true,
		Secure: strings.HasPrefix(s.cfg.Origin, "https://"), SameSite: http.SameSiteStrictMode, MaxAge: 300})
}

func (s *Server) takeCeremony(r *http.Request, kind string) (webauthn.SessionData, bool) {
	c, err := r.Cookie(ceremonyCookie)
	if err != nil {
		return webauthn.SessionData{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cer, found := s.ceremony[c.Value]
	delete(s.ceremony, c.Value) // one try
	if !found || cer.kind != kind || time.Now().After(cer.expires) {
		return webauthn.SessionData{}, false
	}
	return cer.data, true
}

func (s *Server) authStatus(w http.ResponseWriter, r *http.Request) {
	keys, err := s.st.Passkeys(r.Context())
	if err != nil {
		s.storeErr(w, err)
		return
	}
	signedIn := false
	if c, err := r.Cookie(sessionCookie); err == nil {
		signedIn = s.st.ValidSession(r.Context(), c.Value)
	}
	ok(w, map[string]bool{"signed_in": signedIn, "set_up": len(keys) > 0})
}

// Make a passkey: the first one needs the set-up code from the server's settings; more need you signed in.
func (s *Server) registerBegin(w http.ResponseWriter, r *http.Request) {
	if wait := s.limit.hit("auth:"+clientIP(r), 10, 10*time.Minute); wait > 0 {
		tooMany(w, wait)
		return
	}
	var in struct {
		SetupCode string `json:"setup_code"`
	}
	if !read(w, r, &in, 4<<10) {
		return
	}
	o, err := s.owner(r)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	if len(o.creds) == 0 {
		if s.cfg.SetupCode == "" || subtle.ConstantTimeCompare([]byte(strings.TrimSpace(in.SetupCode)), []byte(s.cfg.SetupCode)) != 1 {
			fail(w, http.StatusForbidden, "That set-up code is not right.")
			return
		}
	} else {
		c, err := r.Cookie(sessionCookie)
		if err != nil || !s.st.ValidSession(r.Context(), c.Value) || r.Header.Get("X-Callback") != "1" {
			fail(w, http.StatusForbidden, "Sign in to add another passkey.")
			return
		}
	}
	var exclude []protocol.CredentialDescriptor
	for _, c := range o.creds {
		exclude = append(exclude, c.Descriptor())
	}
	opts, data, err := s.wa.BeginRegistration(o,
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
		webauthn.WithExclusions(exclude))
	if err != nil {
		s.storeErr(w, err)
		return
	}
	s.keepCeremony(w, "register", data)
	ok(w, opts)
}

func (s *Server) registerFinish(w http.ResponseWriter, r *http.Request) {
	data, found := s.takeCeremony(r, "register")
	if !found {
		fail(w, http.StatusBadRequest, "Start again: the set-up timed out.")
		return
	}
	o, err := s.owner(r)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	cred, err := s.wa.FinishRegistration(o, data, r)
	if err != nil {
		fail(w, http.StatusBadRequest, "The passkey could not be checked.")
		return
	}
	js, _ := json.Marshal(cred)
	name := "Passkey " + time.Now().In(store.Zone).Format("2 Jan 2006")
	if err := s.st.AddPasskey(r.Context(), base64.RawURLEncoding.EncodeToString(cred.ID), string(js), name); err != nil {
		s.storeErr(w, err)
		return
	}
	if err := s.setSession(w, r); err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, map[string]bool{"signed_in": true})
}

func (s *Server) loginBegin(w http.ResponseWriter, r *http.Request) {
	if wait := s.limit.hit("auth:"+clientIP(r), 20, 10*time.Minute); wait > 0 {
		tooMany(w, wait)
		return
	}
	opts, data, err := s.wa.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationPreferred))
	if err != nil {
		s.storeErr(w, err)
		return
	}
	s.keepCeremony(w, "login", data)
	ok(w, opts)
}

func (s *Server) loginFinish(w http.ResponseWriter, r *http.Request) {
	data, found := s.takeCeremony(r, "login")
	if !found {
		fail(w, http.StatusBadRequest, "Start again: the sign-in timed out.")
		return
	}
	o, err := s.owner(r)
	if err != nil {
		s.storeErr(w, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	cred, err := s.wa.FinishDiscoverableLogin(func(rawID, userHandle []byte) (webauthn.User, error) {
		return o, nil
	}, data, r)
	if err != nil {
		fail(w, http.StatusUnauthorized, "That passkey is not one of Callback's.")
		return
	}
	js, _ := json.Marshal(cred)
	s.st.UsedPasskey(r.Context(), base64.RawURLEncoding.EncodeToString(cred.ID), string(js))
	if err := s.setSession(w, r); err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, map[string]bool{"signed_in": true})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		s.st.EndSession(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
		Secure: strings.HasPrefix(s.cfg.Origin, "https://"), SameSite: http.SameSiteStrictMode})
	ok(w, map[string]bool{"signed_in": false})
}

func (s *Server) listPasskeys(w http.ResponseWriter, r *http.Request) {
	keys, err := s.st.Passkeys(r.Context())
	if err != nil {
		s.storeErr(w, err)
		return
	}
	ok(w, map[string]any{"passkeys": keys})
}

func (s *Server) deletePasskey(w http.ResponseWriter, r *http.Request) {
	if err := s.st.DeletePasskey(r.Context(), r.PathValue("id")); err != nil {
		if err.Error() == "keep at least one passkey" {
			fail(w, http.StatusBadRequest, "Keep at least one passkey, or you can't sign in.")
			return
		}
		s.storeErr(w, err)
		return
	}
	ok(w, map[string]bool{"deleted": true})
}
