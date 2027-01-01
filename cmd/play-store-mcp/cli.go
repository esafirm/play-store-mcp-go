package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/esafirm/play-store-mcp-go/pkg/playstore"
)

const cliUsage = `Usage: play-store-mcp cli <command> [options]

Everyday commands:
  releases  [--app APP] [--track TRACK]...    releases per track, with version codes and review status
  anrs      [--app APP] [--limit N] [--sample] [--actionable] [--background] [--by-users]
              --sample      add a stack trace to each
              --actionable  leave out ones such as "Main thread idle"
              --background  include ANRs users didn't notice
              --by-users    most affected users first, instead of most reports

Change what users get:
  deploy    --app APP --track TRACK --version CODE --file FILE [--rollout PERCENT] [--notes TEXT]
            [--symbols FILE]... [--validate-only]
  promote   --app APP --from TRACK --to TRACK --version CODE [--rollout PERCENT] [--validate-only]
              --rollout        a percentage: 10 or 10% is a tenth of users, 100 is everyone.
                               Production needs it, other tracks default to 100
              --validate-only  let Play check it, then discard it. Nothing is published

Commands that only read use PLAY_STORE_DEFAULT_PACKAGE without --app.
"<command> --help" shows the options of the commands below.
`

// connector signs in to Google Play. It is only called once the command line is known to be right.
type connector func() (*playstore.Service, playstore.ConsoleClient, error)

// usageError is a wrong command line, which exits with 2 instead of 1.
type usageError struct{ error }

func usagef(format string, args ...any) error { return usageError{fmt.Errorf(format, args...)} }

// usageOrHelp marks a wrong command line, and leaves a request for help as it is.
func usageOrHelp(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return err
	}
	return usageError{err}
}

func writeHelp(ctx context.Context, out io.Writer) error {
	tools, err := listTools(ctx)
	if err != nil {
		return err
	}
	fmt.Fprint(out, cliUsage)
	writeToolList(out, tools)
	return nil
}

// percent is a --rollout value, kept as a fraction.
type percent struct{ fraction *float64 }

func (p *percent) String() string { return "" }

func (p *percent) Set(text string) error {
	value, err := strconv.ParseFloat(strings.TrimSuffix(text, "%"), 64)
	if err != nil {
		return errors.New("use a number such as 10 or 10%")
	}
	value /= 100
	p.fraction = &value
	return nil
}

// list is an option that can be given more than once.
type list []string

func (l *list) String() string     { return "" }
func (l *list) Set(v string) error { *l = append(*l, v); return nil }

// runCLI runs one command.
func runCLI(ctx context.Context, args []string, getenv func(string) string, out io.Writer, connect connector) error {
	if len(args) == 2 && args[0] == "help" {
		args = []string{args[1], "--help"}
	}
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		return writeHelp(ctx, out)
	}
	command := args[0]
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	app := flags.String("app", "", "")

	// Each command returns what to print. Those that change releases take nothing from defaults.
	var action func(*playstore.Service) (string, error)
	var required []string
	switch command {
	case "releases":
		var tracks list
		flags.Var(&tracks, "track", "")
		action = func(s *playstore.Service) (string, error) { return s.GetReleases(ctx, *app, tracks...) }
	case "anrs":
		limit := flags.Int64("limit", 5, "")
		sample := flags.Bool("sample", false, "")
		actionable := flags.Bool("actionable", false, "")
		background := flags.Bool("background", false, "")
		byUsers := flags.Bool("by-users", false, "")
		action = func(s *playstore.Service) (string, error) {
			order := "errorReportCount desc"
			if *byUsers {
				order = "distinctUsers desc"
			}
			return s.GetANRs(ctx, playstore.GetANRsRequest{
				PackageName:          *app,
				PageSize:             *limit,
				UserPerceivedOnly:    !*background,
				ExcludeNonActionable: *actionable,
				OrderBy:              order,
				IncludeSampleReport:  *sample,
			})
		}
	case "deploy":
		required = []string{"app", "track", "version", "file"}
		track := flags.String("track", "", "")
		version := flags.Int64("version", 0, "")
		file := flags.String("file", "", "")
		notes := flags.String("notes", "", "")
		validate := flags.Bool("validate-only", false, "")
		var symbols list
		flags.Var(&symbols, "symbols", "")
		var rollout percent
		flags.Var(&rollout, "rollout", "")
		action = func(s *playstore.Service) (string, error) {
			return outcome(s.DeployApp(ctx, playstore.DeployRequest{
				PackageName: *app, Track: *track, APKPath: *file, VersionCode: *version, ReleaseNotes: *notes,
				Rollout: rollout.fraction, SymbolFiles: symbols, ValidateOnly: *validate,
			}))
		}
	case "promote":
		required = []string{"app", "from", "to", "version"}
		from := flags.String("from", "", "")
		to := flags.String("to", "", "")
		version := flags.Int64("version", 0, "")
		validate := flags.Bool("validate-only", false, "")
		var rollout percent
		flags.Var(&rollout, "rollout", "")
		action = func(s *playstore.Service) (string, error) {
			return outcome(s.PromoteRelease(ctx, playstore.PromoteRequest{
				PackageName: *app, FromTrack: *from, ToTrack: *to, VersionCode: *version,
				Rollout: rollout.fraction, ValidateOnly: *validate,
			}))
		}
	default:
		return runTool(ctx, command, args[1:], getenv, out, connect)
	}

	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return writeHelp(ctx, out)
		}
		return usageError{err}
	}
	if flags.NArg() > 0 {
		return usagef("unexpected argument %q", flags.Arg(0))
	}
	for _, name := range required {
		if value := flags.Lookup(name).Value.String(); value == "" || value == "0" {
			return usagef("%s needs --%s", command, name)
		}
	}
	if *app == "" {
		if *app = getenv("PLAY_STORE_DEFAULT_PACKAGE"); *app == "" {
			return usagef("%s needs --app, or PLAY_STORE_DEFAULT_PACKAGE", command)
		}
	}

	service, _, err := connect()
	if err != nil {
		return err
	}
	text, err := action(service)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, text)
	return err
}

// outcome turns a release that failed into an error, so that the command exits with 1.
func outcome(res *playstore.PlayStoreDeploymentResult, err error) (string, error) {
	if err != nil {
		return "", err
	}
	if !res.Success {
		return "", errors.New(res.Message)
	}
	return res.Message, nil
}
