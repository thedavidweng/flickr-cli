package cli

import (
	"fmt"
	"maps"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/flickr-cli/internal/config"
	"github.com/thedavidweng/flickr-cli/internal/flickr"
	"github.com/thedavidweng/flickr-cli/internal/model"
	"github.com/thedavidweng/flickr-cli/internal/output"
	"github.com/thedavidweng/flickr-cli/internal/safety"
)

func newRenderer(app *AppContext, cmd *cobra.Command) output.Renderer {
	return output.Renderer{
		Out:     cmd.OutOrStdout(),
		Err:     cmd.ErrOrStderr(),
		JSON:    app.JSON,
		Pretty:  app.Pretty,
		Compact: app.Compact,
		Full:    app.Full,
		Quiet:   app.Quiet,
		NoColor: app.NoColor,
		Verbose: app.Verbose,
	}
}

type CmdContext struct {
	App    *AppContext
	Cmd    *cobra.Command
	Args   []string
	Client *flickr.Client
	Config *config.Config
	R      output.Renderer
	Meta   output.RuntimeMetaInput
}

type CmdFunc func(ctx *CmdContext) error

func (ctx *CmdContext) success(data any, warnings ...[]string) error {
	var w []string
	if len(warnings) > 0 {
		w = warnings[0]
	}
	return ctx.R.Success(ctx.Meta, data, w)
}

func (ctx *CmdContext) failure(code, format string, args ...any) error {
	return ctx.R.Failure(ctx.Meta, output.Errorf(code, format, args...))
}

func (ctx *CmdContext) apiFailure(err error) error {
	return ctx.failure(model.ErrFlickrAPI, "%v", err)
}

func withApp(command string, fn CmdFunc) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, args []string) error {
		app := GetAppContext(cmd.Context())
		r := newRenderer(app, cmd)
		meta := output.RuntimeMetaInput{
			Command:   command,
			Profile:   app.Profile,
			RequestID: app.RequestID,
			StartedAt: app.StartedAt,
		}
		return fn(&CmdContext{App: app, Cmd: cmd, Args: args, R: r, Meta: meta})
	}
}

func withClient(command string, fn CmdFunc) func(cmd *cobra.Command, args []string) error {
	return withApp(command, func(ctx *CmdContext) error {
		client, cfg, err := getClient(ctx.App)
		if err != nil {
			return ctx.failure(model.ErrConfig, "%v", err)
		}
		ctx.Client = client
		ctx.Config = cfg
		return fn(ctx)
	})
}

func withAuth(command string, fn CmdFunc) func(cmd *cobra.Command, args []string) error {
	return withClient(command, func(ctx *CmdContext) error {
		if err := requireAuth(&ctx.R, ctx.Meta, ctx.Client); err != nil {
			return err
		}
		return fn(ctx)
	})
}

type pageFields struct {
	Page    int `json:"page"`
	Pages   int `json:"pages"`
	PerPage int `json:"perpage"`
	Total   int `json:"total"`
}

func addPaginationFlags(cmd *cobra.Command) {
	cmd.Flags().Int("page", 1, "page number")
	cmd.Flags().Int("per-page", 50, "items per page")
}

func paginationParams(cmd *cobra.Command, params map[string]string) map[string]string {
	if params == nil {
		params = make(map[string]string, 2)
	}
	page, _ := cmd.Flags().GetInt("page")
	perPage, _ := cmd.Flags().GetInt("per-page")
	params["page"] = strconv.Itoa(page)
	params["per_page"] = strconv.Itoa(perPage)
	return params
}

func nestedPageData(items any, page pageFields) map[string]any {
	return map[string]any{
		"items": items,
		"pagination": map[string]any{
			"page":     page.Page,
			"pages":    page.Pages,
			"per_page": page.PerPage,
			"total":    page.Total,
		},
	}
}

func flatPageData(key string, items any, page pageFields) map[string]any {
	return map[string]any{
		key:     items,
		"page":  page.Page,
		"pages": page.Pages,
		"total": page.Total,
	}
}

func photoSummaries(items []flickr.PhotoListItem, includeOwner bool) []model.PhotoSummary {
	photos := make([]model.PhotoSummary, len(items))
	for i := range items {
		photos[i] = model.PhotoSummary{ID: items[i].ID, Title: items[i].Title}
		if includeOwner {
			photos[i].Owner = items[i].Owner
		}
	}
	return photos
}

func outputTable(ctx *CmdContext, headers ...string) *output.TableWriter {
	tw := output.NewTableWriter(ctx.R.Out)
	tw.Header(headers...)
	return tw
}

func writePhotoTable(ctx *CmdContext, photos []model.PhotoSummary, includeOwner bool) error {
	var tw *output.TableWriter
	if includeOwner {
		tw = outputTable(ctx, "ID", "Title", "Owner")
	} else {
		tw = outputTable(ctx, "ID", "Title")
	}
	for i := range photos {
		if includeOwner {
			tw.Row(photos[i].ID, photos[i].Title, photos[i].Owner)
		} else {
			tw.Row(photos[i].ID, photos[i].Title)
		}
	}
	return tw.Flush()
}

func renderPhotoPage(ctx *CmdContext, items []flickr.PhotoListItem, page pageFields, includeOwner bool) error {
	photos := photoSummaries(items, includeOwner)
	if ctx.App.JSON {
		return ctx.success(nestedPageData(photos, page))
	}
	return writePhotoTable(ctx, photos, includeOwner)
}

func writePhotoLines(ctx *CmdContext, items []flickr.PhotoListItem) {
	for i := range items {
		ctx.R.Human("%s\t%s\n", items[i].ID, items[i].Title)
	}
}

func renderFlatPhotoPage(ctx *CmdContext, key string, items []flickr.PhotoListItem, page pageFields) error {
	if ctx.App.JSON {
		return ctx.success(flatPageData(key, photoSummaries(items, false), page))
	}
	writePhotoLines(ctx, items)
	return nil
}

type mutationSpec struct {
	Command  string
	Method   string
	Resource map[string]any
	PlanMsg  string
	PlanData map[string]any
	PlanFunc func() (map[string]any, error)
}

func (ctx *CmdContext) runMutation(spec mutationSpec, run func() (any, error)) error {
	mutation := safety.Mutation{
		Command:  spec.Command,
		Method:   spec.Method,
		Risk:     safety.ClassifyRisk(spec.Command),
		Resource: spec.Resource,
	}
	gate := safety.Check(safety.GateInput{
		ReadOnly: ctx.App.ReadOnly,
		DryRun:   ctx.App.DryRun,
		Confirm:  ctx.App.Confirm,
	}, mutation)
	if gate.Error != nil {
		return ctx.R.Failure(ctx.Meta, *gate.Error)
	}
	if gate.Planned {
		if spec.PlanMsg != "" {
			ctx.R.Human("%s", spec.PlanMsg)
		}
		data := map[string]any{"planned": true}
		maps.Copy(data, spec.PlanData)
		if spec.PlanFunc != nil {
			extra, err := spec.PlanFunc()
			if err != nil {
				return err
			}
			maps.Copy(data, extra)
		}
		return ctx.success(data)
	}

	data, runErr := run()
	if runErr != nil {
		_ = ctx.appendAudit(mutation, "error", runErr)
		return runErr
	}
	if err := ctx.appendAudit(mutation, "success", nil); err != nil {
		return ctx.failure(model.ErrFilesystem, "audit write failed: %v", err)
	}
	return ctx.success(data)
}

func (ctx *CmdContext) appendAudit(m safety.Mutation, result string, opErr error) error {
	ev := &safety.AuditEvent{
		RequestID: ctx.App.RequestID,
		Profile:   ctx.App.Profile,
		Command:   m.Command,
		Method:    m.Method,
		Resource:  m.Resource,
		Confirmed: ctx.App.Confirm,
		Result:    result,
	}
	if opErr != nil {
		ev.Error = opErr.Error()
	}
	return safety.Append(ctx.auditLogPath(), ev)
}

func (ctx *CmdContext) auditLogPath() string {
	if ctx.Config != nil {
		if p, err := ctx.Config.GetProfile(ctx.App.Profile); err == nil && p.AuditLogPath != "" {
			return p.AuditLogPath
		}
	}
	return config.DefaultAuditLogPath(ctx.App.Profile)
}

func getClient(app *AppContext) (*flickr.Client, *config.Config, error) {
	cfgPath := app.ConfigFile
	if cfgPath == "" {
		cfgPath = config.DefaultConfigPath()
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return nil, nil, fmt.Errorf("not configured. Run 'flickr auth login' to get started")
	}

	profile, err := cfg.GetProfile(app.Profile)
	if err != nil {
		return nil, cfg, fmt.Errorf("not authenticated. Run 'flickr auth login' to get started")
	}

	creds, err := config.CredentialsFromProfileAndEnv(profile)
	if err != nil {
		return nil, cfg, err
	}
	client := flickr.NewClient(creds.APIKey, creds.APISecret, creds.OAuthToken, creds.OAuthTokenSecret)
	client.Retries = app.Retries
	client.RequestInterval = app.RequestInterval
	applyEndpointOverrides(client, &profile.Endpoints)

	return client, cfg, nil
}

func applyEndpointOverrides(client *flickr.Client, e *config.Endpoints) {
	for _, o := range []struct {
		src string
		dst *string
	}{
		{e.REST, &client.Endpoints.REST},
		{e.Upload, &client.Endpoints.Upload},
		{e.RequestToken, &client.Endpoints.RequestToken},
		{e.Authorize, &client.Endpoints.Authorize},
		{e.AccessToken, &client.Endpoints.AccessToken},
	} {
		if o.src != "" {
			*o.dst = o.src
		}
	}
}

func requireAuth(r *output.Renderer, meta output.RuntimeMetaInput, client *flickr.Client) error {
	if !client.IsAuthenticated() {
		return r.Failure(meta, output.ErrorWithDetails(
			model.ErrAuthRequired,
			"Authentication required. Run 'flickr auth login' to authenticate.",
			map[string]any{"profile": meta.Profile},
		))
	}
	return nil
}
