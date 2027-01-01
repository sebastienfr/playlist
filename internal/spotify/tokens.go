package spotify

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/sebastienfr/playlist/internal/firestoreclient"
)

const (
	scopes           = "streaming user-read-email user-read-private user-modify-playback-state playlist-modify-public"
	expiryMargin     = time.Minute
	invalidGrant     = "invalid_grant"
	tokensCollection = "spotify_tokens"
)

type token struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	expiresAt    time.Time
}

func (t token) valid() bool {
	return t.AccessToken != "" && time.Now().Before(t.expiresAt.Add(-expiryMargin))
}

// TokenStore keeps each host's refresh token; an empty one means not connected.
type TokenStore interface {
	RefreshToken(ctx context.Context, host string) (string, error)
	SaveRefreshToken(ctx context.Context, host, refresh string) error
	DeleteRefreshToken(ctx context.Context, host string) error
}

// tokens holds the access tokens in memory; its lock also makes a refresh happen once.
type tokens struct {
	store TokenStore
	mu    sync.Mutex
	app   token
	hosts map[string]token
}

// LoginURL is where a host authorises the app; state comes back unchanged.
func (c *Client) LoginURL(state string) string {
	return c.cfg.AccountsURL + "/authorize?" + url.Values{
		"client_id": {c.cfg.ClientID}, "response_type": {"code"}, "redirect_uri": {c.cfg.RedirectURI},
		"scope": {scopes}, "state": {state},
	}.Encode()
}

// Connect exchanges the code Spotify returned for the host's tokens.
func (c *Client) Connect(ctx context.Context, host, code string) error {
	c.tokens.mu.Lock()
	defer c.tokens.mu.Unlock()
	t, err := c.requestToken(ctx, url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {c.cfg.RedirectURI},
	})
	if err != nil {
		return err
	}
	if err := c.checkAllowed(ctx, t.AccessToken); err != nil {
		return err
	}
	if err := c.tokens.store.SaveRefreshToken(ctx, host, t.RefreshToken); err != nil {
		return err
	}
	c.tokens.hosts[host] = t
	return nil
}

// checkAllowed catches accounts missing from the app's user list: they can
// authorise, then every call answers 403.
func (c *Client) checkAllowed(ctx context.Context, access string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.APIURL+"/me", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+access)
	err = c.do(req, nil)
	var failure *apiError
	if errors.As(err, &failure) && failure.status == http.StatusForbidden {
		return errors.Join(ErrNotAllowed, err)
	}
	return err
}

func (c *Client) Connected(ctx context.Context, host string) (bool, error) {
	refresh, err := c.tokens.store.RefreshToken(ctx, host)
	return refresh != "", err
}

func (c *Client) Disconnect(ctx context.Context, host string) error {
	c.tokens.mu.Lock()
	defer c.tokens.mu.Unlock()
	delete(c.tokens.hosts, host)
	return c.tokens.store.DeleteRefreshToken(ctx, host)
}

// AccessToken returns a valid token for the host, refreshed when needed.
func (c *Client) AccessToken(ctx context.Context, host string) (string, error) {
	c.tokens.mu.Lock()
	defer c.tokens.mu.Unlock()
	if t := c.tokens.hosts[host]; t.valid() {
		return t.AccessToken, nil
	}
	refresh, err := c.tokens.store.RefreshToken(ctx, host)
	if err != nil {
		return "", err
	}
	if refresh == "" {
		return "", ErrNotConnected
	}
	t, err := c.requestToken(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}})
	var failure *apiError
	if errors.As(err, &failure) && strings.Contains(failure.detail, invalidGrant) {
		return "", errors.Join(ErrNotConnected, c.tokens.store.DeleteRefreshToken(ctx, host))
	}
	if err != nil {
		return "", err
	}
	if t.RefreshToken != "" && t.RefreshToken != refresh {
		if err := c.tokens.store.SaveRefreshToken(ctx, host, t.RefreshToken); err != nil {
			return "", err
		}
	}
	c.tokens.hosts[host] = t
	return t.AccessToken, nil
}

func (c *Client) appToken(ctx context.Context) (string, error) {
	c.tokens.mu.Lock()
	defer c.tokens.mu.Unlock()
	if c.tokens.app.valid() {
		return c.tokens.app.AccessToken, nil
	}
	t, err := c.requestToken(ctx, url.Values{"grant_type": {"client_credentials"}})
	if err != nil {
		return "", err
	}
	c.tokens.app = t
	return t.AccessToken, nil
}

func (c *Client) requestToken(ctx context.Context, form url.Values) (token, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.AccountsURL+"/api/token", strings.NewReader(form.Encode()))
	if err != nil {
		return token{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(c.cfg.ClientID, c.cfg.ClientSecret)
	var t token
	if err := c.do(req, &t); err != nil {
		return token{}, err
	}
	t.expiresAt = time.Now().Add(time.Duration(t.ExpiresIn) * time.Second)
	return t, nil
}

type firestoreTokens struct{ client *firestore.Client }

type tokenRecord struct {
	RefreshToken string `firestore:"refresh_token"`
}

// NewTokenStore keeps the refresh tokens in Firestore.
func NewTokenStore(client *firestore.Client) TokenStore { return firestoreTokens{client} }

func (s firestoreTokens) ref(host string) *firestore.DocumentRef {
	return s.client.Collection(tokensCollection).Doc(host)
}

func (s firestoreTokens) RefreshToken(ctx context.Context, host string) (string, error) {
	snap, err := s.ref(host).Get(ctx)
	if firestoreclient.IsMissing(snap, err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var rec tokenRecord
	err = snap.DataTo(&rec)
	return rec.RefreshToken, err
}

func (s firestoreTokens) SaveRefreshToken(ctx context.Context, host, refresh string) error {
	_, err := s.ref(host).Set(ctx, tokenRecord{RefreshToken: refresh})
	return err
}

func (s firestoreTokens) DeleteRefreshToken(ctx context.Context, host string) error {
	_, err := s.ref(host).Delete(ctx)
	return err
}
