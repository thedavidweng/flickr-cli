package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/flickr-cli/internal/model"
	"github.com/thedavidweng/flickr-cli/internal/output"
)

var galleriesCmd = &cobra.Command{
	Use:   "galleries",
	Short: "Manage galleries",
}

var galleriesListCmd = &cobra.Command{
	Use:   "list",
	Short: "List galleries",
	RunE: withAuth("galleries.list", func(ctx *CmdContext) error {
		page, _ := ctx.Cmd.Flags().GetInt("page")
		perPage, _ := ctx.Cmd.Flags().GetInt("per-page")

		params := map[string]string{
			"user_id":  "me",
			"page":     fmt.Sprintf("%d", page),
			"per_page": fmt.Sprintf("%d", perPage),
		}

		var result struct {
			Galleries struct {
				Gallery []struct {
					ID          string `json:"id"`
					Title       string `json:"title"`
					Description string `json:"description"`
					Photos      int    `json:"count_photos"`
				} `json:"gallery"`
				Page    int `json:"page"`
				Pages   int `json:"pages"`
				PerPage int `json:"perpage"`
				Total   int `json:"total"`
			} `json:"galleries"`
		}

		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.galleries.getList", params, &result); err != nil {
			return ctx.R.Failure(ctx.Meta, output.Errorf(model.ErrFlickrAPI, "%v", err))
		}

		if ctx.App.JSON {
			return ctx.R.Success(ctx.Meta, map[string]any{
				"galleries": result.Galleries.Gallery,
				"page":      result.Galleries.Page,
				"pages":     result.Galleries.Pages,
				"total":     result.Galleries.Total,
			}, nil)
		}

		for _, g := range result.Galleries.Gallery {
			ctx.R.Human("%s\t%s (%d photos)\n", g.ID, g.Title, g.Photos)
		}
		return nil
	}),
}

var galleriesPhotosCmd = &cobra.Command{
	Use:   "photos [gallery-id]",
	Short: "List photos in a gallery",
	Args:  cobra.ExactArgs(1),
	RunE: withAuth("galleries.photos", func(ctx *CmdContext) error {
		page, _ := ctx.Cmd.Flags().GetInt("page")
		perPage, _ := ctx.Cmd.Flags().GetInt("per-page")

		params := map[string]string{
			"gallery_id": ctx.Args[0],
			"page":       fmt.Sprintf("%d", page),
			"per_page":   fmt.Sprintf("%d", perPage),
		}

		var result struct {
			Gallery struct {
				ID    string `json:"id"`
				Title string `json:"title"`
			} `json:"gallery"`
			Photos struct {
				Photo []struct {
					ID    string `json:"id"`
					Title string `json:"title"`
				} `json:"photo"`
				Page    int `json:"page"`
				Pages   int `json:"pages"`
				PerPage int `json:"perpage"`
				Total   int `json:"total"`
			} `json:"photos"`
		}

		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.galleries.getPhotos", params, &result); err != nil {
			return ctx.R.Failure(ctx.Meta, output.Errorf(model.ErrFlickrAPI, "%v", err))
		}

		if ctx.App.JSON {
			return ctx.R.Success(ctx.Meta, map[string]any{
				"gallery": result.Gallery,
				"photos":  result.Photos.Photo,
				"page":    result.Photos.Page,
				"pages":   result.Photos.Pages,
				"total":   result.Photos.Total,
			}, nil)
		}

		for _, p := range result.Photos.Photo {
			ctx.R.Human("%s\t%s\n", p.ID, p.Title)
		}
		return nil
	}),
}

func init() {
	galleriesListCmd.Flags().Int("page", 1, "page number")
	galleriesListCmd.Flags().Int("per-page", 50, "items per page")
	galleriesPhotosCmd.Flags().Int("page", 1, "page number")
	galleriesPhotosCmd.Flags().Int("per-page", 50, "items per page")

	galleriesCmd.AddCommand(galleriesListCmd)
	galleriesCmd.AddCommand(galleriesPhotosCmd)
}
