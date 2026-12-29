// Package app is the upcloud-ai command line: a cobra root with the mcp and
// version commands.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"runtime/debug"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"

	"github.com/marinx/upcloud-ai/internal/mcpserver"
	"github.com/marinx/upcloud-ai/internal/tools"
	"github.com/marinx/upcloud-ai/internal/upc"
)

// version is set at build time
var version string

const envToolsets = "UPCLOUD_AI_TOOLSETS"

// deps are the parts tests replace, so they never touch the real keyring or
// the real API.
type deps struct {
	keyring upc.Keyring
	newAPI  func(token, version string) (upc.API, error)
}

// Run runs the upcloud-ai command line with args (without the program name).
func Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	return run(ctx, args, stdin, stdout, stderr, deps{
		keyring: upc.SystemKeyring{},
		newAPI: func(token, v string) (upc.API, error) {
			c, err := upc.New(upc.Options{Token: token, Version: v})
			if err != nil {
				return nil, err
			}
			return c, nil
		},
	})
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, d deps) error {
	root := &cobra.Command{
		Use:           "upcloud-ai",
		Short:         "Read-only UpCloud tools for AI assistants (unofficial)",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.SetArgs(args)
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.AddCommand(versionCmd(), mcpCmd(ctx, d))
	return root.ExecuteContext(ctx)
}

func versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "upcloud-ai %s\n", currentVersion())
			return err
		},
	}
}

func currentVersion() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "dev"
}

func mcpCmd(ctx context.Context, d deps) *cobra.Command {
	var toolsets string
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Run the MCP server on stdin and stdout",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !cmd.Flags().Changed("toolsets") {
				if v := strings.TrimSpace(os.Getenv(envToolsets)); v != "" {
					toolsets = v
				}
			}
			return serveMCP(ctx, cmd, d, toolsets)
		},
	}
	cmd.Flags().StringVar(&toolsets, "toolsets", "all",
		`toolsets to serve: "all" or a comma-separated list of core, compute, network, services, cost, security (env `+envToolsets+`)`)
	return cmd
}

func serveMCP(ctx context.Context, cmd *cobra.Command, d deps, toolsets string) error {
	sets, err := tools.ParseToolsets(toolsets)
	if err != nil {
		return err
	}
	token, src, err := upc.ResolveToken(os.Getenv, d.keyring)
	if err != nil {
		return err
	}

	v := currentVersion()
	logger := slog.New(slog.NewTextHandler(cmd.ErrOrStderr(), nil))
	logger.Info("starting MCP server", "version", v, "token_source", string(src), "toolsets", toolsets)

	api, err := d.newAPI(token, v)
	if err != nil {
		return err
	}
	reg, err := tools.NewRegistry(tools.All()...)
	if err != nil {
		return err
	}
	srv, err := mcpserver.New(api, reg, mcpserver.Options{Version: v, Toolsets: sets, Logger: logger})
	if err != nil {
		return err
	}

	// Close stdin on shutdown when possible, so a blocked read ends. Never
	// close stdout, like the SDK's StdioTransport.
	in, ok := cmd.InOrStdin().(io.ReadCloser)
	if !ok {
		in = io.NopCloser(cmd.InOrStdin())
	}
	err = srv.Run(ctx, &mcp.IOTransport{Reader: in, Writer: nopWriteCloser{cmd.OutOrStdout()}})
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }
