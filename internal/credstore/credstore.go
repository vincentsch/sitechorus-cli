// Package credstore keeps the saved logins in credentials.json next to the
// config file, and guards every change to it and to config.yaml with one
// lock file. The file is a superset of rungrad's credentials shape, written
// atomically with 0600 permissions in a 0700 directory. There is no OS
// keyring.
package credstore

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/vincentsch/rungrad/config"
	"gopkg.in/yaml.v3"

	"github.com/vincentsch/sitechorus-cli/internal/oauth"
)

// LockFileName is the lock file in the config directory.
const LockFileName = "sitechorus.lock"

// RefreshSkew is how close to its expiry an access token is renewed.
const RefreshSkew = 60 * time.Second

// Refresh token lifetimes of the plugin: 30 days without use, and at most 90
// days after the login.
const (
	refreshIdleLifetime = 30 * 24 * time.Hour
	refreshMaxLifetime  = 90 * 24 * time.Hour
)

const (
	fileVersion     = 1
	defaultLockWait = 45 * time.Second
)

var (
	// ErrBusy means another sitechorus command held the lock for too long.
	ErrBusy = errors.New("another sitechorus command is changing the saved logins")
	// ErrLoginEnded means the site no longer accepts the stored login. Its
	// tokens were removed; the saved site stays.
	ErrLoginEnded = errors.New("the login has ended")
)

// User is the WordPress user a login belongs to.
type User struct {
	ID          int64  `json:"id"`
	DisplayName string `json:"display_name"`
}

// Entry is one saved login. Token, display_name and validated_at are
// rungrad's fields; the rest are sitechorus's.
type Entry struct {
	Token        string `json:"token"`
	DisplayName  string `json:"display_name,omitempty"`
	ValidatedAt  string `json:"validated_at,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
	// ExpiresAt is when the access token expires (RFC 3339).
	ExpiresAt   string `json:"expires_at,omitempty"`
	Scope       string `json:"scope,omitempty"`
	ClientID    string `json:"client_id,omitempty"`
	Connection  string `json:"connection,omitempty"`
	User        *User  `json:"user,omitempty"`
	LoggedInAt  string `json:"logged_in_at,omitempty"`
	RefreshedAt string `json:"refreshed_at,omitempty"`
}

// LoggedIn reports whether the entry holds a token.
func (e Entry) LoggedIn() bool { return e.Token != "" }

// ExpiresSoon reports whether the access token expires within RefreshSkew
// of now. An unknown expiry never counts as soon; an unreadable one does.
func (e Entry) ExpiresSoon(now time.Time) bool {
	if e.ExpiresAt == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339, e.ExpiresAt)
	if err != nil {
		return true
	}
	return !now.Add(RefreshSkew).Before(t)
}

// RefreshExpiresEstimate is the plugin's rule for when the refresh token
// runs out: the earlier of 30 days after its last use and 90 days after the
// login. It is an estimate; the server decides.
func (e Entry) RefreshExpiresEstimate() (time.Time, bool) {
	login, err := time.Parse(time.RFC3339, e.LoggedInAt)
	if err != nil || e.RefreshToken == "" {
		return time.Time{}, false
	}
	lastUse := login
	if t, err := time.Parse(time.RFC3339, e.RefreshedAt); err == nil && t.After(login) {
		lastUse = t
	}
	idle, max := lastUse.Add(refreshIdleLifetime), login.Add(refreshMaxLifetime)
	if idle.Before(max) {
		return idle, true
	}
	return max, true
}

// ClearTokens removes the tokens and what belongs to them, keeping who the
// login was for.
func (e *Entry) ClearTokens() {
	e.Token, e.RefreshToken, e.ExpiresAt, e.Scope, e.RefreshedAt, e.Connection = "", "", "", "", "", ""
}

// File is credentials.json.
type File struct {
	Version int              `json:"version"`
	Entries map[string]Entry `json:"entries"`
}

// Entry returns the saved login of profile.
func (f File) Entry(profile string) (Entry, bool) {
	e, ok := f.Entries[profile]
	return e, ok
}

// Set saves the login of profile.
func (f *File) Set(profile string, e Entry) {
	if f.Entries == nil {
		f.Entries = map[string]Entry{}
	}
	f.Entries[profile] = e
}

// Delete forgets the login of profile.
func (f *File) Delete(profile string) { delete(f.Entries, profile) }

// Rename moves the login of from to to.
func (f *File) Rename(from, to string) {
	if e, ok := f.Entries[from]; ok {
		delete(f.Entries, from)
		f.Set(to, e)
	}
}

// FileError is a config or credentials file that cannot be read or written.
type FileError struct {
	Path string
	Err  error
}

func (e *FileError) Error() string { return fmt.Sprintf("%s: %v", e.Path, e.Err) }

func (e *FileError) Unwrap() error { return e.Err }

// Store is the config and credentials files of one run.
type Store struct {
	ConfigPath      string
	CredentialsPath string
	// LockWait bounds how long a change waits for another command; zero
	// means 45 seconds.
	LockWait time.Duration
}

// LockPath is the lock file next to the config file.
func (s Store) LockPath() string { return filepath.Join(filepath.Dir(s.ConfigPath), LockFileName) }

// LoadConfig reads config.yaml without the lock.
func (s Store) LoadConfig() (config.Config, error) {
	cfg, err := config.Store{Override: s.ConfigPath}.LoadConfig()
	if err != nil {
		return config.Config{}, &FileError{Path: s.ConfigPath, Err: err}
	}
	return cfg, nil
}

// LoadCredentials reads credentials.json without the lock. A missing file
// is empty.
func (s Store) LoadCredentials() (File, error) {
	f := File{Version: fileVersion, Entries: map[string]Entry{}}
	data, err := os.ReadFile(s.CredentialsPath)
	if errors.Is(err, os.ErrNotExist) || (err == nil && len(bytes.TrimSpace(data)) == 0) {
		return f, nil
	}
	if err != nil {
		return File{}, &FileError{Path: s.CredentialsPath, Err: err}
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return File{}, &FileError{Path: s.CredentialsPath, Err: errors.New("the file is not valid JSON")}
	}
	if f.Entries == nil {
		f.Entries = map[string]Entry{}
	}
	return f, nil
}

// Update runs change under the lock with both files freshly read, then
// writes back whichever file it changed. This is the only way the files are
// changed, so two commands never lose each other's changes.
func (s Store) Update(change func(cfg *config.Config, creds *File) error) error {
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	return s.updateLocked(change)
}

func (s Store) updateLocked(change func(cfg *config.Config, creds *File) error) error {
	cfg, err := s.LoadConfig()
	if err != nil {
		return err
	}
	creds, err := s.LoadCredentials()
	if err != nil {
		return err
	}
	cfgBefore, _ := yaml.Marshal(cfg)
	credsBefore, _ := json.Marshal(creds)
	if err := change(&cfg, &creds); err != nil {
		return err
	}
	if cfgAfter, _ := yaml.Marshal(cfg); !bytes.Equal(cfgBefore, cfgAfter) {
		if cfg.Version == 0 {
			cfg.Version = 1
		}
		if err := (config.Store{Override: s.ConfigPath}).SaveConfig(cfg); err != nil {
			return &FileError{Path: s.ConfigPath, Err: err}
		}
	}
	if credsAfter, _ := json.Marshal(creds); !bytes.Equal(credsBefore, credsAfter) {
		if err := s.saveCredentials(creds); err != nil {
			return err
		}
	}
	return nil
}

func (s Store) saveCredentials(f File) error {
	f.Version = fileVersion
	if f.Entries == nil {
		f.Entries = map[string]Entry{}
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(s.CredentialsPath, append(data, '\n'), 0o600); err != nil {
		return &FileError{Path: s.CredentialsPath, Err: err}
	}
	return nil
}

// RenewRequest asks Renew for a usable access token.
type RenewRequest struct {
	Profile string
	// Force renews even a token that is not about to expire, because the
	// site refused it. Rejected is that token: when the stored token has
	// changed since, another command already renewed it.
	Force    bool
	Rejected string
	Now      time.Time
	// Refresh exchanges the refresh token once.
	Refresh func(ctx context.Context, refreshToken string) (*oauth.Token, error)
}

// Renew returns the login of a profile with an access token that does not
// expire within RefreshSkew. Under the lock it reads the file again, since
// another command may have renewed the login already, and only then
// exchanges the refresh token, once, saving the rotated pair. When the site
// answers invalid_grant the login has ended: the tokens are removed and
// ErrLoginEnded returned. Any other failure leaves the login unchanged.
func (s Store) Renew(ctx context.Context, r RenewRequest) (Entry, error) {
	unlock, err := s.lock()
	if err != nil {
		return Entry{}, err
	}
	defer unlock()
	creds, err := s.LoadCredentials()
	if err != nil {
		return Entry{}, err
	}
	entry, ok := creds.Entry(r.Profile)
	if !ok || !entry.LoggedIn() {
		return Entry{}, ErrLoginEnded
	}
	if r.Force && entry.Token != r.Rejected {
		return entry, nil
	}
	if !r.Force && !entry.ExpiresSoon(r.Now) {
		return entry, nil
	}
	var refreshErr error
	if entry.RefreshToken == "" {
		refreshErr = ErrLoginEnded
	} else {
		tok, err := r.Refresh(ctx, entry.RefreshToken)
		switch {
		case err == nil:
			entry.Token = tok.AccessToken
			if tok.RefreshToken != "" {
				entry.RefreshToken = tok.RefreshToken
			}
			if tok.Scope != "" {
				entry.Scope = tok.Scope
			}
			entry.ExpiresAt = ExpiryAfter(r.Now, tok.ExpiresIn)
			entry.RefreshedAt = r.Now.UTC().Format(time.RFC3339)
		case oauth.ErrorCode(err) == oauth.ErrInvalidGrant:
			refreshErr = ErrLoginEnded
		default:
			return Entry{}, err
		}
	}
	saveErr := s.updateLocked(func(_ *config.Config, f *File) error {
		if refreshErr != nil {
			entry.ClearTokens()
		}
		f.Set(r.Profile, entry)
		return nil
	})
	if refreshErr != nil {
		return Entry{}, refreshErr
	}
	return entry, saveErr
}

// ExpiryAfter is the RFC 3339 time expiresIn seconds after now, or "" when
// the lifetime is unknown.
func ExpiryAfter(now time.Time, expiresIn int) string {
	if expiresIn <= 0 {
		return ""
	}
	return now.Add(time.Duration(expiresIn) * time.Second).UTC().Format(time.RFC3339)
}

// lock takes the lock file, waiting for other commands for at most
// LockWait, and returns the function that lets go.
func (s Store) lock() (func(), error) {
	path := s.LockPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, &FileError{Path: path, Err: err}
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, &FileError{Path: path, Err: err}
	}
	wait := s.LockWait
	if wait == 0 {
		wait = defaultLockWait
	}
	deadline := time.Now().Add(wait)
	for {
		ok, err := tryLockFile(file)
		if err != nil {
			file.Close()
			return nil, &FileError{Path: path, Err: err}
		}
		if ok {
			return func() {
				_ = unlockFile(file)
				_ = file.Close()
			}, nil
		}
		if time.Now().After(deadline) {
			file.Close()
			return nil, ErrBusy
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// writeFileAtomic writes data to a temporary file in the same directory and
// renames it into place, so a reader never sees half a file. A new
// directory is created with 0700.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".credentials-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
