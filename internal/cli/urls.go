package cli

import (
	"github.com/spf13/cobra"

	"github.com/thedavidweng/flickr-cli/internal/model"
	"github.com/thedavidweng/flickr-cli/internal/output"
)

var urlsCmd = &cobra.Command{
	Use:   "urls",
	Short: "URL lookup utilities",
}

var urlsLookupUserCmd = &cobra.Command{
	Use:   "lookup-user [url]",
	Short: "Look up a user by profile URL",
	Args:  cobra.ExactArgs(1),
	RunE: withAuth("urls.lookupUser", func(ctx *CmdContext) error {
		params := map[string]string{
			"url": ctx.Args[0],
		}

		var result struct {
			User struct {
				ID       string `json:"id"`
				Username string `json:"username"`
			} `json:"user"`
		}

		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.urls.lookupUser", params, &result); err != nil {
			return ctx.R.Failure(ctx.Meta, output.Errorf(model.ErrFlickrAPI, "%v", err))
		}

		if ctx.App.JSON {
			return ctx.R.Success(ctx.Meta, result.User, nil)
		}

		ctx.R.Human("%s\t%s\n", result.User.ID, result.User.Username)
		return nil
	}),
}

func init() {
	urlsCmd.AddCommand(urlsLookupUserCmd)
}
