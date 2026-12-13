package cli

import (
	"github.com/spf13/cobra"

	"github.com/thedavidweng/flickr-cli/internal/model"
	"github.com/thedavidweng/flickr-cli/internal/output"
)

var statsCmd = &cobra.Command{
	Use:   "stats",
	Short: "View statistics",
}

var statsPopularCmd = &cobra.Command{
	Use:   "popular",
	Short: "Show popular photos",
	RunE: withAuth("stats.popular", func(ctx *CmdContext) error {
		params := map[string]string{
			"user_id": "me",
		}

		var result struct {
			Photos struct {
				Photo []struct {
					ID    string `json:"id"`
					Title string `json:"title"`
					Views int    `json:"views"`
				} `json:"photo"`
			} `json:"photos"`
		}

		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.stats.getPopularPhotos", params, &result); err != nil {
			return ctx.R.Failure(ctx.Meta, output.Errorf(model.ErrFlickrAPI, "%v", err))
		}

		if ctx.App.JSON {
			return ctx.R.Success(ctx.Meta, map[string]any{
				"photos": result.Photos.Photo,
			}, nil)
		}

		for _, p := range result.Photos.Photo {
			ctx.R.Human("%s\t%s (%d views)\n", p.ID, p.Title, p.Views)
		}
		return nil
	}),
}

func init() {
	statsCmd.AddCommand(statsPopularCmd)
}
