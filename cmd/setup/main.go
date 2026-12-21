// Command setup installs Kalcp and optionally opens local registration.
// The optional JSON registration fragment contains paths and must stay local.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/prabogey/kalcp/internal/buildinfo"
	"github.com/prabogey/kalcp/internal/kalshi"
	"github.com/prabogey/kalcp/internal/mcpserver"
)

var (
	errOptions  = errors.New("choose one setup action and a supported client. Never pass a credential as an argument")
	errStorage  = errors.New("I couldn't update the local files. Check write access or close any running Kalcp session and retry")
	errRollback = errors.New("I couldn't restore all installation files. I kept the recovery copies in the private setup directory. Pause here for repair")
	errProfile  = errors.New("I couldn't confirm the existing installation. I left it alone. Check that this is the original host and user")
	errBuild    = errors.New("I couldn't build Kalcp. Check the checkout, Go version and access to dependencies, then retry")
	errRotate   = errors.New("This host already has signed access. Keep it unless you want to change or disconnect the key")
)

type options struct {
	desktop                                bool // Internal actions performed for --connect.
	client, action, attempt, running, from string
	replace, bundle, secretPipe, startOver bool
}

func parse(args []string) (options, error) {
	var o options
	flags := flag.NewFlagSet("setup", flag.ContinueOnError)
	// Invalid arguments may themselves contain credentials.
	flags.SetOutput(io.Discard)
	flags.StringVar(&o.client, "client", "auto", "auto, codex, claude or json")
	flags.StringVar(&o.running, "running-build", "", "build ID observed in the active client's Kalcp startup metadata")
	flags.StringVar(&o.from, "from", "", "verified setup path for a pin that predates --update")
	flags.BoolVar(&o.startOver, "start-over", false, "allow preserving a damaged setup record separately with --cancel")
	flags.BoolVar(&o.replace, "replace", false, "confirm changing an existing signed profile")
	flags.BoolVar(&o.bundle, "bundle", false, "use the server built alongside this helper by the preparation script")
	flags.StringVar(&o.attempt, "attempt", "", "public key fingerprint from the current setup request")
	flags.BoolVar(&o.secretPipe, "secret-stdin", false, "accept a private pipe from the agent secret store on finish")
	actions := []string{"status", "install", "update", "rollback", "connect", "reuse", "public", "prepare-key", "finish", "cancel"}
	for _, action := range actions {
		flags.Bool(action, false, action)
	}
	if flags.Parse(args) != nil || flags.NArg() != 0 {
		return o, errOptions
	}
	for _, action := range actions {
		if flags.Lookup(action).Value.String() == "true" {
			if o.action != "" {
				return o, errOptions
			}
			o.action = action
		}
	}
	if o.action == "" {
		o.action = "status"
	}
	if o.switching() && !o.bundle || o.from != "" && (o.action != "update" || !filepath.IsAbs(o.from)) {
		return o, errOptions
	}
	if o.running != "" && (!validBuild.MatchString(o.running) || !o.switching() && o.action != "status" && o.action != "install") {
		return o, errOptions
	}
	if (o.attempt != "") != (o.action == "finish") || (o.secretPipe && o.action != "finish") {
		return o, errOptions
	}
	if o.startOver && o.action != "cancel" {
		return o, errOptions
	}
	if o.replace && o.action != "connect" && o.action != "public" && o.action != "prepare-key" && o.action != "finish" {
		return o, errOptions
	}
	return o, nil
}

type result struct {
	HelperBuild  string             `json:"helper_build,omitempty"`
	Requested    string             `json:"requested_build,omitempty"`
	Installed    string             `json:"installed_build,omitempty"`
	Running      string             `json:"running_build,omitempty"`
	Activation   string             `json:"activation,omitempty"`
	DesktopKey   string             `json:"last_desktop_key,omitempty"`
	Pending      bool               `json:"pending,omitempty"`
	Busy         bool               `json:"busy,omitempty"`
	Cancelled    bool               `json:"cancelled,omitempty"`
	Host         string             `json:"host"`
	Client       string             `json:"client,omitempty"`
	Mode         string             `json:"mode,omitempty"`
	Verified     string             `json:"verified,omitempty"`
	Registration string             `json:"registration,omitempty"`
	Servers      map[string]command `json:"mcpServers,omitempty"`
	PublicKey    string             `json:"public_key,omitempty"`
	Secret       *secretRequest     `json:"secret_request,omitempty"`
	Next         string             `json:"next,omitempty"`
}

// Describes the host interaction, without any field for its value.
// This is a setup response, never an MCP elicitation or chat question.
type secretRequest struct {
	Label       string   `json:"label"`
	Environment string   `json:"environment"`
	Resume      []string `json:"resume_args"`
}

func takeSecret(pipe *os.File) (string, error) {
	id := os.Getenv(secretName)
	// No child process, including Go or the client's CLI, needs these.
	for _, name := range []string{secretName, "KALSHI_API_KEY_ID", "KALSHI_PRIVATE_KEY_PATH", "KALSHI_PRIVATE_KEY_PEM"} {
		if os.Unsetenv(name) != nil {
			return "", errSecret
		}
	}
	if pipe != nil {
		// Only a host-provided pipe is eligible, never an interactive
		// terminal, redirected file, or second source of credentials.
		info, err := pipe.Stat()
		if err != nil || info.Mode()&os.ModeNamedPipe == 0 || id != "" {
			return "", errSecret
		}
		data, err := io.ReadAll(io.LimitReader(pipe, 131))
		defer clear(data)
		if err != nil || len(data) > 130 {
			return "", errSecret
		}
		id = string(data)
	}
	return id, nil
}

func main() {
	o, err := parse(os.Args[1:])
	var pipe *os.File
	if err == nil && o.secretPipe {
		pipe = os.Stdin
	}
	id, secretErr := takeSecret(pipe)
	if secretErr != nil {
		err = secretErr
	}
	r := result{Host: runtime.GOOS + "/" + runtime.GOARCH}
	if err == nil && o.switching() && (r.Host != "darwin/arm64" || buildinfo.Commit == "") {
		err = errors.New("use a verified Apple silicon release helper to update or roll back")
	}
	if buildinfo.Commit != "" {
		r.HelperBuild = buildinfo.ID()
	}
	if err == nil && o.action != "cancel" {
		r.Client, err = selectClient(o.client, findCLI, os.Getenv)
	}
	if err == nil {
		base, e := os.UserConfigDir()
		if e != nil || !filepath.IsAbs(base) {
			err = errPrivate
		} else {
			paths := hostPaths(runtime.GOOS, base, os.Getenv("LOCALAPPDATA"))
			err = run(o, &r, paths, id, build, verify, runCLI, showDesktop)
		}
	}
	if err != nil {
		r.Next = err.Error()
		_ = json.NewEncoder(os.Stdout).Encode(r)
		os.Exit(1)
	}
	_ = json.NewEncoder(os.Stdout).Encode(r)
}

func executable() string {
	if runtime.GOOS == "windows" {
		return "kalcp.exe"
	}
	return "kalcp"
}

func currentProfile(account, target string) (kalshi.Profile, string, error) {
	var empty kalshi.Profile
	bin, bErr := os.Lstat(target)
	if bErr == nil && !bin.Mode().IsRegular() || bErr != nil && !errors.Is(bErr, os.ErrNotExist) {
		return empty, "", errProfile
	}
	info, err := os.Lstat(account)
	if errors.Is(err, os.ErrNotExist) && errors.Is(bErr, os.ErrNotExist) {
		return empty, "none", nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return empty, "", errProfile
	}
	ref, err := kalshi.ReadProfile(account)
	if err != nil {
		return empty, "", errProfile
	}
	if ref.Public {
		return ref, "public", nil
	}
	if _, err := os.Stat(ref.KeyPath); !errors.Is(err, os.ErrNotExist) && protectKey(ref.KeyPath, target, account) != nil {
		return empty, "", errProfile
	}
	return ref, "signed", nil
}

func run(o options, r *result, paths setupPaths, id string, buildServer func(string, bool) error, check func(string, string, bool) error, cli clientCLI, show func(connection) error) error {
	dir := paths.install
	if o.action != "status" {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return errPrivate
		}
	}
	info, err := os.Lstat(dir)
	if o.action == "status" && errors.Is(err, os.ErrNotExist) {
		r.Mode = "none"
		return nil
	}
	if err != nil || !info.IsDir() || !outsideCheckout(dir) {
		return errPrivate
	}
	lockPath := filepath.Join(dir, "setup.lock")
	if o.action == "status" {
		// Never report an in-flight change as a completed connection. Inspect
		// existing files only, without creating a lock on older installations.
		if info, e := os.Lstat(lockPath); e == nil && info.Mode().IsRegular() {
			lock, e := os.Open(lockPath)
			if e != nil {
				return errPrivate
			}
			defer lock.Close()
			if lockSetup(lock) != nil {
				r.Busy = true
				r.Next = "Setup is still open. Finish on this computer and check again."
				return nil
			}
		}
	} else {
		if err := secureDirectory(dir); err != nil {
			return err
		}
		if info, err := os.Lstat(lockPath); err == nil && (!info.Mode().IsRegular() || !privateFile(lockPath, info)) || err != nil && !errors.Is(err, os.ErrNotExist) {
			return errPrivate
		}
		lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return errPrivate
		}
		defer lock.Close()
		if lockSetup(lock) != nil {
			return errors.New("Another setup is running on this host. Wait for it to finish and retry")
		}
	}
	// Hold one lock across the window, including retries. The same actions
	// also serve the noninteractive installer.
	act := func(o options, out *result, id string) error {
		return execute(o, out, paths, id, buildServer, check, cli)
	}
	if o.action == "connect" {
		return connect(o, r, act, show)
	}
	return act(o, r, id)
}

func execute(o options, r *result, paths setupPaths, id string, buildServer func(string, bool) error, check func(string, string, bool) error, cli clientCLI) error {
	dir := paths.install
	target, account := filepath.Join(dir, executable()), filepath.Join(dir, "account.json")
	current, mode, err := currentProfile(account, target)
	if err != nil {
		return err
	}
	r.Mode = mode
	r.Running = o.running
	if o.action == "status" {
		r.Installed = installedBuild(target)
		r.compareBuilds()
		if !o.desktop && paths.keys != "" {
			pending, pendingErr := pendingKey(paths.keys, false, current)
			r.Pending = pendingErr == nil
			r.DesktopKey = desktopKeyState(paths.keys, current.KeyPath, pending)
		}
		return nil
	}
	reuse := o.switching() || o.action == "reuse" || o.action == "install" && mode != "none" || o.action == "public" && mode == "public"
	if reuse && mode == "none" {
		return errProfile
	}
	if mode == "signed" && !reuse && !o.replace && o.action != "cancel" {
		return errRotate
	}

	if o.action == "prepare-key" || o.action == "finish" || o.action == "public" || o.action == "cancel" {
		if err := paths.secureKeys(o.action == "prepare-key"); err != nil {
			return err
		}
	}
	if o.action == "cancel" {
		// A desktop cancellation belongs to the public key shown in that tab.
		if o.attempt != "" {
			path, err := pendingKey(paths.keys, false, current)
			if err != nil {
				return err
			}
			if err := checkAttempt(path, o.attempt); err != nil {
				return err
			}
		}
		if err := cancelPending(paths.keys, current, o.startOver); err != nil {
			return err
		}
		r.Cancelled = true
		r.Next = "I cancelled the pending connection. Your saved access and key files are unchanged."
		return nil
	}

	server := command{target, []string{"--config", account}}
	var apply func() error
	if o.switching() {
		r.Installed = installedBuild(target)
		apply, err = existingRegistration(cli, r.Client, server)
	} else {
		apply, err = registration(cli, r.Client, server)
	}
	if err != nil {
		return err
	}
	if o.action == "public" {
		if err := cancelPending(paths.keys, current, false); err != nil {
			return err
		}
	}
	ref := kalshi.Profile{Public: true}
	if reuse {
		ref = current
	}
	if o.action == "prepare-key" || o.action == "finish" {
		path, err := pendingKey(paths.keys, o.action == "prepare-key", current)
		if err != nil {
			return err
		}
		if o.action == "prepare-key" {
			r.PublicKey, err = publicKey(path)
			if err != nil {
				return err
			}
			if o.desktop {
				return rememberDesktopKey(paths.keys, path)
			}
			resume := []string{"--finish", "--client", r.Client, "--attempt", fingerprint(r.PublicKey)}
			if o.bundle {
				resume = append(resume, "--bundle")
			}
			if o.replace {
				resume = append(resume, "--replace")
			}
			r.Secret = &secretRequest{Label: "Kalshi API Key ID", Environment: secretName, Resume: resume}
			r.Next = "Register this public key with read access only at https://kalshi.com/account/profile. Enter the API Key ID only in the host's private secret field."
			return nil
		}
		ref, err = signedProfile(path, id, o.attempt)
		if err != nil {
			return err
		}
	}

	stage, err := os.MkdirTemp(dir, ".setup-")
	if err != nil {
		return errStorage
	}
	binary := filepath.Join(stage, executable())
	plan, err := stageServer(o, target, binary, ref.Public, buildServer, check)
	if err != nil {
		_ = os.RemoveAll(stage)
		return err
	}
	r.Requested = plan.id
	checkCandidate := plan.check
	if plan.helper != "" {
		checkCandidate = func(program, profile string, public bool) error {
			if err := plan.check(program, profile, public); err != nil {
				return err
			}
			if saveRelease(dir, binary, plan.helper, plan.id) != nil {
				return errStorage
			}
			return rememberPrevious(target, program, stage)
		}
	}
	candidate := installation{binary: binary, target: target, account: account,
		reuse: reuse, replace: mode != "none" && !reuse, profile: ref}
	if o.action == "finish" || plan.id != "" {
		// Reopen the installed paths as a fresh MCP process before we discard
		// the backups. A failed restart must roll back just like a failed add.
		register := apply
		apply = func() error {
			if err := plan.check(target, account, ref.Public); err != nil {
				return err
			}
			if register != nil {
				return register()
			}
			return nil
		}
	}
	err = candidate.commit(checkCandidate, apply)
	if !errors.Is(err, errRollback) {
		_ = os.RemoveAll(stage)
	}
	if err != nil {
		var pathErr *os.PathError
		if errors.As(err, &pathErr) {
			return errStorage
		}
		return err
	}
	if o.action == "finish" {
		// An interrupted cleanup is also handled on the next prepare.
		_ = cancelPending(paths.keys, ref, false)
	}
	r.Mode = "signed"
	if ref.Public {
		r.Mode = "public"
	}
	r.Verified = "draft_buy_limit"
	r.Installed = r.Requested
	r.Registration = "confirmed"
	r.Next = "Reload the client if needed and check that this conversation can see Kalcp's drafting tool."
	if r.Client == "json" {
		r.Registration = "pending"
		r.Servers = map[string]command{"kalcp": server}
		r.Next = "Merge the entry through the client's supported settings and confirm tool discovery."
	}
	r.compareBuilds()
	if o.action == "rollback" && !ref.Public {
		r.Activation = "reload_required"
		r.Next = "Restored the previous build offline. The signed profile is unchanged. Only public startup was tested. Reconnect and confirm signed mode in a fresh session."
	}
	return nil
}

func outsideCheckout(dir string) bool {
	root, err := filepath.Abs(".")
	if err != nil {
		return false
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(root, resolved)
	return err != nil || !filepath.IsLocal(rel)
}

func build(binary string, bundle bool) error {
	if bundle {
		self, err := os.Executable()
		if err != nil {
			return errBuild
		}
		return copyProgram(filepath.Join(filepath.Dir(self), executable()), binary)
	}
	module, err := os.ReadFile("go.mod")
	if err != nil || strings.TrimSpace(strings.SplitN(string(module), "\n", 2)[0]) != "module github.com/prabogey/kalcp" {
		return errBuild
	}
	return exec.Command("go", "build", "-trimpath", "-o", binary, ".").Run()
}

// The candidate server must confirm the requested mode and real MCP discovery.
// No market lookup or order is needed to test the connection.
func verify(binary, profile string, public bool) error {
	return verifyBuild(binary, profile, public, buildinfo.ID(), nil)
}

func verifyBuild(binary, profile string, public bool, want string, observed *string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "--config", profile)
	var diagnostic bytes.Buffer
	cmd.Stderr = &diagnostic
	client := mcp.NewClient(&mcp.Implementation{Name: "kalcp-setup", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		switch {
		case bytes.Contains(diagnostic.Bytes(), []byte("could not verify read-only access")):
			return errScope
		case bytes.Contains(diagnostic.Bytes(), []byte("Kalshi authentication failed")):
			return errRejected
		case bytes.Contains(diagnostic.Bytes(), []byte("invalid Kalshi read budget")):
			return errBudget
		default:
			return errOffline
		}
	}
	defer session.Close()
	info := session.InitializeResult().ServerInfo
	if info == nil || info.Name != "kalcp" || !validBuild.MatchString(info.Version) || want != "" && info.Version != want {
		return errors.New("MCP verification failed. Use the server and setup helper from the same release")
	}
	expected := mcpserver.SignedStatus
	if public {
		expected = mcpserver.PublicStatus
	}
	if !strings.HasPrefix(session.InitializeResult().Instructions, expected) {
		return errors.New("server did not confirm the requested access mode")
	}
	list, err := session.ListTools(ctx, nil)
	if err != nil || list.NextCursor != "" || len(list.Tools) != 1 || list.Tools[0].Name != "draft_buy_limit" ||
		list.Tools[0].Annotations == nil || !list.Tools[0].Annotations.ReadOnlyHint {
		return errors.New("MCP verification failed. Expected only the read-only draft_buy_limit tool")
	}
	if observed != nil {
		*observed = info.Version
	}
	return nil
}
