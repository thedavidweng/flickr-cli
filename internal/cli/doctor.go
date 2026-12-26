package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/flickr-cli/internal/config"
	"github.com/thedavidweng/flickr-cli/internal/flickr"
)

type doctorCheck struct {
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Message string `json:"message,omitempty"`
}

var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Check configuration and connectivity",
	RunE: withApp("doctor", func(ctx *CmdContext) error {
		checks := doctorRun(ctx.Cmd.Context(), ctx.App)
		if ctx.App.JSON {
			return ctx.success(map[string]any{"checks": checks})
		}

		allOK := true
		for _, c := range checks {
			status := "PASS"
			if !c.OK {
				status = "FAIL"
				allOK = false
			}
			if c.Message != "" {
				ctx.R.Human("[%s] %s: %s\n", status, c.Name, c.Message)
			} else {
				ctx.R.Human("[%s] %s\n", status, c.Name)
			}
		}
		if allOK {
			ctx.R.Human("\nAll checks passed.\n")
		} else {
			ctx.R.Human("\nSome checks failed.\n")
		}
		return nil
	}),
}

func doctorRun(ctx context.Context, app *AppContext) []doctorCheck {
	var checks []doctorCheck
	add := func(name string, ok bool, message string) {
		checks = append(checks, doctorCheck{Name: name, OK: ok, Message: message})
	}
	fail := func(name, message string) []doctorCheck {
		add(name, false, message)
		return checks
	}

	cfgPath := app.ConfigFile
	if cfgPath == "" {
		cfgPath = config.DefaultConfigPath()
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return fail("config", err.Error()+"; run 'flickr auth login' to create a profile")
	}
	add("config", true, "")

	profile, err := cfg.GetProfile(app.Profile)
	if err != nil {
		return fail("profile", err.Error()+"; run 'flickr auth login' to create a profile")
	}
	add("profile", true, "")

	creds, err := config.CredentialsFromProfileAndEnv(profile)
	if err != nil {
		return fail("credentials", err.Error())
	}
	if !creds.HasAPIKey() {
		return fail("api_key", "API key is not configured")
	}
	add("api_key", true, "")

	if !creds.IsAuthenticated() {
		return fail("oauth", "OAuth credentials are not configured; run 'flickr auth login'")
	}
	add("oauth", true, "")

	client := flickr.NewClient(creds.APIKey, creds.APISecret, creds.OAuthToken, creds.OAuthTokenSecret)
	applyEndpointOverrides(client, &profile.Endpoints)
	if err := client.TestEcho(ctx); err != nil {
		return fail("api_connection", err.Error())
	}
	add("api_connection", true, "")
	return checks
}
