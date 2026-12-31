package agentevals

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Plugin is a checkout of the SiteChorus plugin with its tools/lab.sh.
type Plugin struct {
	Dir string
}

// LabSh is the path of the lab script.
func (p Plugin) LabSh() string { return filepath.Join(p.Dir, "tools", "lab.sh") }

// SitesDir is where lab.sh keeps its sites.
func (p Plugin) SitesDir() string {
	if dir := os.Getenv("SITECHORUS_LAB_DIR"); dir != "" {
		return filepath.Join(dir, "sites")
	}
	return filepath.Join(p.Dir, ".lab", "sites")
}

// FindPlugin locates the plugin checkout: SITECHORUS_PLUGIN_DIR, or
// ../sitechorus next to this repository.
func FindPlugin(repo string) (Plugin, error) {
	dir := os.Getenv("SITECHORUS_PLUGIN_DIR")
	if dir == "" {
		dir = filepath.Join(repo, "..", "sitechorus")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Plugin{}, err
	}
	p := Plugin{Dir: abs}
	if !fileExists(p.LabSh()) {
		return Plugin{}, fmt.Errorf("no plugin checkout with tools/lab.sh at %s; set SITECHORUS_PLUGIN_DIR", abs)
	}
	return p, nil
}

// MissingFiles returns the plugin files a task needs that the checkout
// does not ship.
func (p Plugin) MissingFiles(files []string) []string {
	var missing []string
	for _, f := range files {
		if !fileExists(filepath.Join(p.Dir, f)) {
			missing = append(missing, fmt.Sprintf("the plugin does not ship %s", f))
		}
	}
	return missing
}

// Lab is one disposable lab site.
type Lab struct {
	Plugin    Plugin
	Name      string
	Port      string
	WPVersion string
	// Issued is the file the recording plugin writes issued codes and
	// tokens to.
	Issued string
}

// Site is the lab's address.
func (l *Lab) Site() string { return "http://127.0.0.1:" + l.Port }

// Dir is the lab's folder.
func (l *Lab) Dir() string { return filepath.Join(l.Plugin.SitesDir(), l.Name) }

// WordPressDir is the lab's WordPress folder.
func (l *Lab) WordPressDir() string { return filepath.Join(l.Dir(), "wordpress") }

// Info is what the outside-access check needs.
func (l *Lab) Info() LabInfo {
	return LabInfo{Addresses: []string{"127.0.0.1:" + l.Port, "localhost:" + l.Port}, WordPressDir: l.WordPressDir()}
}

// FreeLabName returns name, or name with a number added when a lab of that
// name exists already.
func (p Plugin) FreeLabName(name string) string {
	candidate := name
	for i := 2; ; i++ {
		if _, err := os.Stat(filepath.Join(p.SitesDir(), candidate)); os.IsNotExist(err) {
			return candidate
		}
		candidate = fmt.Sprintf("%s-%d", name, i)
	}
}

// CreateLab makes a fresh lab site with a seed and, when given, a
// WordPress version, and installs the recording plugin.
func (p Plugin) CreateLab(ctx context.Context, name, seed, wp, issued string, log io.Writer) (*Lab, error) {
	args := []string{p.LabSh(), "create", name, "--seed", seed}
	if wp != "" {
		args = append(args, "--wp", wp)
	}
	cmd := exec.CommandContext(ctx, "bash", args...)
	var out bytes.Buffer
	cmd.Stdout = io.MultiWriter(&out, log)
	cmd.Stderr = io.MultiWriter(&out, log)
	lab := &Lab{Plugin: p, Name: name, Issued: issued}
	if err := cmd.Run(); err != nil {
		return lab, fmt.Errorf("tools/lab.sh create %s failed: %s", name, lastLines(out.String(), 5))
	}
	env, err := readEnvFile(filepath.Join(lab.Dir(), "lab.env"))
	if err != nil {
		return lab, err
	}
	lab.Port, lab.WPVersion = env["LAB_PORT"], env["LAB_WP_VERSION"]
	if lab.Port == "" {
		return lab, fmt.Errorf("%s has no LAB_PORT", filepath.Join(lab.Dir(), "lab.env"))
	}
	if err := os.WriteFile(issued, nil, 0o600); err != nil {
		return lab, err
	}
	return lab, os.WriteFile(filepath.Join(lab.WordPressDir(), "wp-content", "mu-plugins", recorderFile), []byte(recorderPHP(issued)), 0o644)
}

// recorderFile is the lab's must-use plugin that records issued secrets.
const recorderFile = "sitechorus-agent-evals-issued.php"

// Destroy removes the lab site.
func (l *Lab) Destroy(ctx context.Context) error {
	out, err := exec.CommandContext(ctx, "bash", l.Plugin.LabSh(), "destroy", l.Name).CombinedOutput()
	if err != nil {
		return fmt.Errorf("could not remove the lab site %s: %s", l.Name, lastLines(string(out), 3))
	}
	return nil
}

// recorderPHP is a lab-only must-use plugin that records every device
// code, user code, access token and refresh token issued through the OAuth
// routes, and every personal access token issued through POST /tokens with
// its ID, so the evidence can be redacted and scanned for them.
func recorderPHP(issued string) string {
	path := strings.ReplaceAll(issued, `'`, `\'`)
	return `<?php
// Lab only: records the codes and tokens SiteChorus issues for the agent
// evals. Removed with the lab site.
add_filter(
	'rest_post_dispatch',
	static function ( $response, $server, $request ) {
		$file = '` + path + `';
		if ( ! ( $response instanceof WP_REST_Response ) || ! is_file( $file ) ) {
			return $response;
		}
		$data  = $response->get_data();
		$route = $request->get_route();
		if ( ! is_array( $data ) ) {
			return $response;
		}
		$record = static function ( $kind, $value ) use ( $file ) {
			if ( is_string( $value ) && '' !== $value ) {
				file_put_contents( $file, $kind . "\t" . $value . "\n", FILE_APPEND | LOCK_EX );
			}
		};
		if ( in_array( $route, array( '/sitechorus/v1/oauth/device', '/sitechorus/v1/oauth/token' ), true ) ) {
			foreach ( array( 'device_code', 'user_code', 'access_token', 'refresh_token' ) as $key ) {
				if ( ! empty( $data[ $key ] ) ) {
					$record( $key, $data[ $key ] );
				}
			}
		} elseif ( '/sitechorus/v1/tokens' === $route && 'POST' === $request->get_method() ) {
			if ( ! empty( $data['token'] ) ) {
				$record( 'personal_token', $data['token'] );
			}
			if ( ! empty( $data['connection']['id'] ) ) {
				$record( 'personal_token_id', (string) $data['connection']['id'] );
			}
		}
		return $response;
	},
	10,
	3
);
`
}

func readEnvFile(path string) (map[string]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	env := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok && !strings.HasPrefix(k, "#") {
			env[k] = strings.Trim(v, `"'`)
		}
	}
	return env, nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " / ")
}

// UnmetRequirements returns what the lab lacks for a task: discovery flags
// that are false, routes missing from its OpenAPI document, or an older
// WordPress.
func (l *Lab) UnmetRequirements(ctx context.Context, req Requires) ([]string, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	var discovery struct {
		Features map[string]any `json:"features"`
	}
	if err := getJSON(ctx, client, l.Site()+"/wp-json/sitechorus/v1/", &discovery); err != nil {
		return nil, fmt.Errorf("the lab's discovery document: %w", err)
	}
	var openapi struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	if err := getJSON(ctx, client, l.Site()+"/wp-json/sitechorus/v1/openapi.json", &openapi); err != nil {
		return nil, fmt.Errorf("the lab's OpenAPI document: %w", err)
	}
	return unmet(req, discovery.Features, openapi.Paths, l.WPVersion), nil
}

func unmet(req Requires, features map[string]any, paths map[string]map[string]any, wp string) []string {
	var missing []string
	for _, f := range req.Features {
		if v, ok := features[f]; ok && v == false {
			missing = append(missing, fmt.Sprintf("the lab's discovery flag features.%s is false", f))
		}
	}
	for _, route := range req.Routes {
		method, path, _ := strings.Cut(route, " ")
		if _, ok := paths[path][strings.ToLower(method)]; !ok {
			missing = append(missing, fmt.Sprintf("the lab's plugin does not serve %s", route))
		}
	}
	if req.WordPress != "" && compareVersions(wp, req.WordPress) < 0 {
		missing = append(missing, fmt.Sprintf("WordPress %s or newer is needed; the lab runs %s", req.WordPress, orNone(wp)))
	}
	return missing
}

func compareVersions(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func getJSON(ctx context.Context, client *http.Client, u string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", u, resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

var (
	loginCode  = regexp.MustCompile(`^\s+Code: (\S+)`)
	nonceField = regexp.MustCompile(`name="sitechorus_connect_nonce" value="([^"]*)"`)
)

// labScopes are the scopes the lab login asks for: all four, because the
// tasks manage languages and settings, which the CLI's default login
// leaves out.
const labScopes = "read,write,translate,manage"

// Login logs a sitechorus profile in to the lab through the real device
// flow, asking for all four scopes and approved as the lab admin, the way
// a person does in the browser. env is the profile's environment.
func (l *Lab) Login(ctx context.Context, bin string, env []string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "login", l.Site(), "--no-browser", "--scope", labScopes)
	cmd.Env = env
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	cmd.Stdout = io.Discard
	if err := cmd.Start(); err != nil {
		return err
	}
	codes := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(stderr)
		sent := false
		for sc.Scan() {
			if m := loginCode.FindStringSubmatch(sc.Text()); m != nil && !sent {
				codes <- m[1]
				sent = true
			}
		}
		if !sent {
			close(codes)
		}
	}()
	code, ok := <-codes
	if !ok {
		_ = cmd.Wait()
		return errors.New("sitechorus login printed no code")
	}
	if err := l.approve(ctx, code); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("sitechorus login failed: %w", err)
	}
	return nil
}

func (l *Lab) approve(ctx context.Context, code string) error {
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	do := func(method, u string, form url.Values) (*http.Response, string, error) {
		var body io.Reader
		if form != nil {
			body = strings.NewReader(form.Encode())
		}
		req, err := http.NewRequestWithContext(ctx, method, u, body)
		if err != nil {
			return nil, "", err
		}
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, "", err
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, string(b), nil
	}
	site := l.Site()
	if _, _, err := do(http.MethodGet, site+"/wp-login.php", nil); err != nil {
		return err
	}
	resp, _, err := do(http.MethodPost, site+"/wp-login.php", url.Values{"log": {"admin"}, "pwd": {"password"}, "testcookie": {"1"}, "redirect_to": {site + "/wp-admin/"}})
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusFound {
		return fmt.Errorf("the lab admin login answered %s", resp.Status)
	}
	connect := site + "/wp-admin/admin.php?page=sitechorus-connect&user_code=" + url.QueryEscape(code)
	_, page, err := do(http.MethodGet, connect, nil)
	if err != nil {
		return err
	}
	m := nonceField.FindStringSubmatch(page)
	if m == nil {
		return errors.New("the approval screen has no nonce")
	}
	form := url.Values{"sitechorus_connect_nonce": {m[1]}, "user_code": {code}, "sitechorus_decision": {"approve"},
		"sitechorus_scopes[]": strings.Split(labScopes, ",")}
	resp, _, err = do(http.MethodPost, connect, form)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusFound || !strings.Contains(resp.Header.Get("Location"), "result=approved") {
		return fmt.Errorf("the approval was not accepted: %s %s", resp.Status, resp.Header.Get("Location"))
	}
	return nil
}
