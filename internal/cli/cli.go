// Package cli wires the Cobra command tree for actual-tui.
// It handles only authentication/session commands (login, logout, whoami).
// Data commands (accounts, transactions, budget…) are delegated to the
// official @actual-app/cli.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/B-E-L-E-N-Cluster/actual-tui/internal/auth"
	"github.com/B-E-L-E-N-Cluster/actual-tui/internal/client"
	"github.com/B-E-L-E-N-Cluster/actual-tui/internal/config"
	"github.com/B-E-L-E-N-Cluster/actual-tui/internal/token"
	"github.com/B-E-L-E-N-Cluster/actual-tui/internal/tui"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// ---------------------------------------------------------------------------
// deps — injectable dependencies for testing
// ---------------------------------------------------------------------------

// deps bundles all external dependencies that commands need. Tests inject fakes;
// the real binary wires in the actual implementations via realDeps().
type deps struct {
	loginMethods   func(ctx context.Context, server string) ([]string, error)
	loginOpenID    func(ctx context.Context, server string) (string, error)
	loginPassword  func(ctx context.Context, server, password string) (string, error)
	promptPassword func() (string, error) // reads a password without echo from the TTY
	store          token.Store
	out            io.Writer
}

// realDeps wires the actual implementations.
func realDeps() deps {
	return deps{
		loginMethods:  auth.LoginMethods,
		loginOpenID:   auth.LoginOpenID,
		loginPassword: auth.LoginPassword,
		promptPassword: func() (string, error) {
			fmt.Fprint(os.Stderr, "Password: ")
			pw, err := term.ReadPassword(int(os.Stdin.Fd()))
			fmt.Fprintln(os.Stderr) // newline after hidden input
			if err != nil {
				return "", fmt.Errorf("read password: %w", err)
			}
			return string(pw), nil
		},
		store: token.Default(),
		out:   os.Stdout,
	}
}

// ---------------------------------------------------------------------------
// NewRootCmd — public entry point used by main.go
// ---------------------------------------------------------------------------

// NewRootCmd returns the root Cobra command wired with real dependencies.
func NewRootCmd() *cobra.Command {
	return newRootCmd(realDeps())
}

// ---------------------------------------------------------------------------
// newRootCmd — used by tests
// ---------------------------------------------------------------------------

// newRootCmd builds the full command tree with the given deps. It is used by
// tests to inject fakes.
func newRootCmd(d deps) *cobra.Command {
	root := &cobra.Command{
		Use:          "actual-tui",
		Short:        "TUI and session manager for Actual Budget",
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTUI(cmd, d)
		},
	}

	root.AddCommand(newLoginCmd(d))
	root.AddCommand(newLogoutCmd(d))
	root.AddCommand(newWhoamiCmd(d))
	root.AddCommand(newExecCmd(d))

	return root
}

// ---------------------------------------------------------------------------
// exec — run the official `actual` CLI authenticated with the stored session.
// This is the bridge that lets agents/scripts (and the user) use @actual-app/cli
// without ever handling the token: it is read from the keyring and injected into
// the child process environment only.
//   actual-tui exec accounts list
//   actual-tui exec transactions list --account <id> --start 1970-01-01 --end 2999-12-31
// ---------------------------------------------------------------------------

func newExecCmd(d deps) *cobra.Command {
	return &cobra.Command{
		Use:                "exec [actual args...]",
		Short:              "Run the official 'actual' CLI authenticated with your stored session",
		Long:               "Runs the official @actual-app/cli, injecting ACTUAL_SERVER_URL/ACTUAL_SYNC_ID/ACTUAL_SESSION_TOKEN from your stored login. The token is read from the OS keyring and passed only via the child process environment — never printed.",
		DisableFlagParsing: true, // pass flags like --start straight through to `actual`
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
				return cmd.Help()
			}
			bin, argv, env, err := prepareExec(d, args)
			if err != nil {
				return err
			}
			// Replace this process with the official CLI; stdio passes through.
			return syscall.Exec(bin, argv, env)
		},
	}
}

// prepareExec resolves the binary, argv and environment for `exec`. Split out so
// it is unit-testable without actually replacing the process.
func prepareExec(d deps, args []string) (bin string, argv []string, env []string, err error) {
	if len(args) == 0 {
		return "", nil, nil, fmt.Errorf("usage: actual-tui exec <actual args...>  (e.g. actual-tui exec accounts list)")
	}
	ctx, err := config.LoadContext()
	if err != nil {
		return "", nil, nil, fmt.Errorf("load context: %w", err)
	}
	if ctx.ServerURL == "" {
		return "", nil, nil, fmt.Errorf("not logged in — run 'actual-tui login' first")
	}
	tok, err := d.store.Get(ctx.ServerURL)
	if err != nil || tok == "" {
		return "", nil, nil, fmt.Errorf("not logged in — run 'actual-tui login' first")
	}
	bin, err = client.ResolveBin("")
	if err != nil {
		return "", nil, nil, err
	}
	env = append(os.Environ(),
		"ACTUAL_SERVER_URL="+ctx.ServerURL,
		"ACTUAL_SYNC_ID="+ctx.SyncID,
		"ACTUAL_SESSION_TOKEN="+tok,
	)
	argv = append([]string{filepath.Base(bin)}, args...)
	return bin, argv, env, nil
}

// ---------------------------------------------------------------------------
// runTUI — bare `actual-tui` launches the full-screen TUI
// ---------------------------------------------------------------------------

// runTUI loads the saved context and stored token, builds a data client, and
// launches the TUI. If no server is configured or no token is stored, it prints
// a hint to log in and returns nil (no error) so the bare command exits cleanly.
func runTUI(cmd *cobra.Command, d deps) error {
	ctx, err := config.LoadContext()
	if err != nil {
		return fmt.Errorf("load context: %w", err)
	}
	if ctx.ServerURL == "" {
		fmt.Fprintln(d.out, "run 'actual-tui login' first")
		return nil
	}
	tok, err := d.store.Get(ctx.ServerURL)
	if err != nil || tok == "" {
		fmt.Fprintln(d.out, "run 'actual-tui login' first")
		return nil
	}

	c, err := client.New(ctx.ServerURL, ctx.SyncID, tok, "")
	if err != nil {
		return fmt.Errorf("build client: %w", err)
	}
	label := fmt.Sprintf("Context: %s · Budget: %s", ctx.ServerURL, ctx.SyncID)
	return tui.RunWithContext(cmd.Context(), c, label)
}

// ---------------------------------------------------------------------------
// login
// ---------------------------------------------------------------------------

func newLoginCmd(d deps) *cobra.Command {
	var (
		flagServer   string
		flagBudget   string
		flagMethod   string
		flagPassword bool
		flagJSON     bool
	)

	cmd := &cobra.Command{
		Use:   "login",
		Short: "Authenticate with an Actual Budget server",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()

			// 1. Resolve server.
			server := flagServer
			if server == "" {
				return errors.New("server required (use --server or ACTUAL_SERVER_URL)")
			}

			// 2. Choose method.
			method := flagMethod
			if method == "" && flagPassword {
				method = "password"
			}
			if method == "" {
				// Auto-detect via server.
				methods, err := d.loginMethods(ctx, server)
				if err != nil {
					return fmt.Errorf("detect login methods: %w", err)
				}
				method = "password" // safe fallback
				for _, m := range methods {
					if m == "openid" {
						method = "openid"
						break
					}
				}
			}

			// 3. Perform login.
			var tok string
			var err error
			switch method {
			case "openid":
				tok, err = d.loginOpenID(ctx, server)
			case "password":
				pw := os.Getenv("ACTUAL_PASSWORD")
				if pw == "" {
					pw, err = d.promptPassword()
					if err != nil {
						return err
					}
				}
				tok, err = d.loginPassword(ctx, server, pw)
			default:
				return fmt.Errorf("unknown login method %q (use openid or password)", method)
			}
			if err != nil {
				return err
			}

			// 4. Store token.
			if err := d.store.Set(server, tok); err != nil {
				return fmt.Errorf("save token: %w", err)
			}

			// 5. Persist context (server + budget).
			budget := flagBudget
			if err := config.SaveContext(config.Context{
				ServerURL: server,
				SyncID:    budget,
			}); err != nil {
				// Non-fatal: warn but don't fail the login.
				fmt.Fprintf(os.Stderr, "warning: could not save context: %v\n", err)
			}

			// 6. Output success — never print the token.
			if flagJSON {
				return json.NewEncoder(d.out).Encode(map[string]interface{}{
					"server":   server,
					"method":   method,
					"loggedIn": true,
				})
			}
			fmt.Fprintf(d.out, "Logged in to %s via %s.\n", server, method)
			return nil
		},
	}

	cmd.Flags().StringVar(&flagServer, "server", os.Getenv("ACTUAL_SERVER_URL"), "Actual server URL")
	cmd.Flags().StringVar(&flagBudget, "budget", os.Getenv("ACTUAL_SYNC_ID"), "Budget sync ID")
	cmd.Flags().StringVar(&flagMethod, "method", "", "Login method (openid|password)")
	cmd.Flags().BoolVar(&flagPassword, "password", false, "Force password login method")
	cmd.Flags().BoolVar(&flagJSON, "json", false, "Output result as JSON")

	return cmd
}

// ---------------------------------------------------------------------------
// logout
// ---------------------------------------------------------------------------

func newLogoutCmd(d deps) *cobra.Command {
	var flagServer string

	cmd := &cobra.Command{
		Use:   "logout",
		Short: "Remove the stored session token for a server",
		RunE: func(cmd *cobra.Command, args []string) error {
			server := flagServer
			if server == "" {
				// Fall back to saved context.
				ctx, err := config.LoadContext()
				if err == nil {
					server = ctx.ServerURL
				}
			}
			if server == "" {
				return errors.New("server required (use --server or ACTUAL_SERVER_URL, or login first)")
			}

			if err := d.store.Delete(server); err != nil {
				return fmt.Errorf("delete token: %w", err)
			}

			fmt.Fprintf(d.out, "Logged out of %s.\n", server)
			return nil
		},
	}

	cmd.Flags().StringVar(&flagServer, "server", os.Getenv("ACTUAL_SERVER_URL"), "Actual server URL")

	return cmd
}

// ---------------------------------------------------------------------------
// whoami
// ---------------------------------------------------------------------------

func newWhoamiCmd(d deps) *cobra.Command {
	var flagJSON bool

	cmd := &cobra.Command{
		Use:   "whoami",
		Short: "Show the current session information",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, err := config.LoadContext()
			if err != nil {
				return fmt.Errorf("load context: %w", err)
			}

			server := ctx.ServerURL
			budget := ctx.SyncID

			loggedIn := false
			if server != "" {
				_, err := d.store.Get(server)
				loggedIn = err == nil
			}

			if flagJSON {
				return json.NewEncoder(d.out).Encode(map[string]interface{}{
					"server":   server,
					"budget":   budget,
					"loggedIn": loggedIn,
				})
			}

			fmt.Fprintf(d.out, "Server:   %s\n", server)
			fmt.Fprintf(d.out, "Budget:   %s\n", budget)
			fmt.Fprintf(d.out, "LoggedIn: %v\n", loggedIn)
			return nil
		},
	}

	cmd.Flags().BoolVar(&flagJSON, "json", false, "Output result as JSON")

	return cmd
}
