package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"

	playmcp "github.com/esafirm/play-store-mcp-go/pkg/mcp"
	"github.com/esafirm/play-store-mcp-go/pkg/playstore"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// hasOwnCommand lists the tools with a hand-written command, so they aren't offered twice.
var hasOwnCommand = []string{"deploy_app", "promote_release", "get_releases", "get_anrs"}

// opensEdit lists the tools that only read, but need a draft edit for it.
var opensEdit = []string{"list_tracks", "get_testers", "get_store_listings", "list_listing_images"}

// schema is the part of a tool's JSON schema that the options are made from.
type schema struct {
	Properties map[string]property `json:"properties"`
	Required   []string            `json:"required"`
}

type property struct {
	Type        any    `json:"type"` // "string", or ["null", "string"]
	Description string `json:"description"`
	Items       *struct {
		Type any `json:"type"`
	} `json:"items"`
}

func (p property) is(name string) bool { return isType(p.Type, name) }

func isType(t any, name string) bool {
	if list, ok := t.([]any); ok {
		return slices.Contains(list, any(name))
	}
	return t == name
}

// openTools starts the MCP server inside this process, so that commands and MCP share one set of tools.
// The client may be nil when the tools are only listed.
func openTools(ctx context.Context, service *playstore.Service, console playstore.ConsoleClient) (*mcp.ClientSession, error) {
	quiet := slog.New(slog.DiscardHandler)
	server := playmcp.NewServer(service, playmcp.ServerConfig{Name: serverName, Version: serverVersion, Console: console}, quiet)
	serverSide, clientSide := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverSide, nil); err != nil {
		return nil, err
	}
	return mcp.NewClient(&mcp.Implementation{Name: "cli", Version: serverVersion}, nil).Connect(ctx, clientSide, nil)
}

// listTools returns the tools that have no command of their own, sorted by name.
func listTools(ctx context.Context) ([]*mcp.Tool, error) {
	session, err := openTools(ctx, playstore.NewService(nil, nil), (*playstore.GooglePlayClient)(nil))
	if err != nil {
		return nil, err
	}
	defer session.Close()
	result, err := session.ListTools(ctx, nil)
	if err != nil {
		return nil, err
	}
	tools := slices.DeleteFunc(result.Tools, func(t *mcp.Tool) bool { return slices.Contains(hasOwnCommand, t.Name) })
	slices.SortFunc(tools, func(a, b *mcp.Tool) int { return strings.Compare(a.Name, b.Name) })
	return tools, nil
}

func commandName(tool string) string { return strings.ReplaceAll(tool, "_", "-") }

// optionName turns packageName into app, and any other name such as maxStars into max-stars.
func optionName(field string) string {
	if field == "packageName" {
		return "app"
	}
	var b strings.Builder
	for i, r := range field {
		if r >= 'A' && r <= 'Z' && i > 0 && field[i-1] >= 'a' && field[i-1] <= 'z' {
			b.WriteByte('-')
		}
		b.WriteRune(r)
	}
	return strings.ToLower(b.String())
}

// readOnlyTool says whether the tool leaves everything as it was.
func readOnlyTool(t *mcp.Tool) bool { return t.Annotations != nil && t.Annotations.ReadOnlyHint }

func writeToolList(out io.Writer, tools []*mcp.Tool) {
	groups := []struct {
		title string
		has   func(*mcp.Tool) bool
	}{
		{"Only read", func(t *mcp.Tool) bool { return readOnlyTool(t) && !slices.Contains(opensEdit, t.Name) }},
		{"Read, but can cancel a release that the same account is uploading, for example in CI", func(t *mcp.Tool) bool { return slices.Contains(opensEdit, t.Name) }},
		{"Change the app on Google Play right away", func(t *mcp.Tool) bool { return !readOnlyTool(t) }},
	}
	for _, g := range groups {
		fmt.Fprintf(out, "\n%s:\n", g.title)
		for _, t := range tools {
			if g.has(t) {
				summary, _, _ := strings.Cut(t.Description, ". ")
				fmt.Fprintf(out, "  %-24s %s\n", commandName(t.Name), summary)
			}
		}
	}
}

func toolSchema(t *mcp.Tool) (schema, error) {
	var s schema
	data, err := json.Marshal(t.InputSchema)
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(data, &s)
}

func writeToolHelp(out io.Writer, t *mcp.Tool, s schema) {
	fmt.Fprintf(out, "%s: %s\n\n", commandName(t.Name), t.Description)
	for _, field := range slices.Sorted(maps.Keys(s.Properties)) {
		note := ""
		switch p := s.Properties[field]; {
		case field == "packageName" && readOnlyTool(t):
			note = " (default: PLAY_STORE_DEFAULT_PACKAGE)"
		case slices.Contains(s.Required, field):
			note = " (required)"
		case p.is("array"):
			note = " (can be repeated)"
		}
		if p := s.Properties[field]; p.Items != nil && isType(p.Items.Type, "object") {
			note += " (each as JSON)"
		}
		fmt.Fprintf(out, "  --%-22s %s%s\n", optionName(field), s.Properties[field].Description, note)
	}
}

// toolArguments reads the options of a tool into its arguments.
func toolArguments(t *mcp.Tool, s schema, args []string, getenv func(string) string) (map[string]any, error) {
	values := map[string]any{}
	flags := flag.NewFlagSet(t.Name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	for field, p := range s.Properties {
		name := optionName(field)
		switch {
		case p.is("boolean"):
			flags.BoolFunc(name, "", func(text string) error {
				value, err := strconv.ParseBool(text)
				values[field] = value
				return err
			})
		case p.is("integer"):
			flags.Func(name, "", func(text string) error {
				value, err := strconv.ParseInt(text, 10, 64)
				values[field] = value
				return err
			})
		case p.is("number"):
			flags.Func(name, "", func(text string) error {
				value, err := strconv.ParseFloat(text, 64)
				values[field] = value
				return err
			})
		case p.is("array"):
			flags.Func(name, "", func(text string) error {
				var item any = text
				if p.Items != nil && isType(p.Items.Type, "object") {
					if err := json.Unmarshal([]byte(text), &item); err != nil {
						return errors.New("use JSON")
					}
				}
				list, _ := values[field].([]any)
				values[field] = append(list, item)
				return nil
			})
		default:
			flags.Func(name, "", func(text string) error { values[field] = text; return nil })
		}
	}
	if err := flags.Parse(args); err != nil {
		return nil, usageOrHelp(err)
	}
	if flags.NArg() > 0 {
		return nil, usagef("unexpected argument %q", flags.Arg(0))
	}
	// A tool that changes something must be told which app.
	if _, wanted := s.Properties["packageName"]; wanted && values["packageName"] == nil && readOnlyTool(t) {
		if app := getenv("PLAY_STORE_DEFAULT_PACKAGE"); app != "" {
			values["packageName"] = app
		}
	}
	for _, field := range s.Required {
		if value, given := values[field]; !given || value == "" {
			return nil, usagef("%s needs --%s", commandName(t.Name), optionName(field))
		}
	}
	return values, nil
}

// runTool runs the tool behind a command such as list-reviews.
func runTool(ctx context.Context, command string, args []string, getenv func(string) string, out io.Writer, connect connector) error {
	tools, err := listTools(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(tools, func(t *mcp.Tool) bool { return commandName(t.Name) == command })
	if i < 0 {
		return usagef("unknown command %q, see help", command)
	}
	s, err := toolSchema(tools[i])
	if err != nil {
		return err
	}
	values, err := toolArguments(tools[i], s, args, getenv)
	if errors.Is(err, flag.ErrHelp) {
		writeToolHelp(out, tools[i], s)
		return nil
	}
	if err != nil {
		return err
	}

	service, console, err := connect()
	if err != nil {
		return err
	}
	session, err := openTools(ctx, service, console)
	if err != nil {
		return err
	}
	defer session.Close()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tools[i].Name, Arguments: values})
	if err != nil {
		return err
	}
	var text strings.Builder
	for _, content := range result.Content {
		if t, ok := content.(*mcp.TextContent); ok {
			text.WriteString(t.Text)
		}
	}
	if result.IsError {
		return errors.New(strings.TrimPrefix(text.String(), "Error: "))
	}
	_, err = fmt.Fprintln(out, text.String())
	return err
}
