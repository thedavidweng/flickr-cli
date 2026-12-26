package cli

import (
	"github.com/spf13/cobra"

	"github.com/thedavidweng/flickr-cli/internal/flickr"
)

var galleriesCmd = &cobra.Command{
	Use:   "galleries",
	Short: "Manage galleries",
}

type galleryListItem struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Photos      int    `json:"count_photos"`
}

type galleriesListResponse struct {
	Galleries struct {
		Gallery []galleryListItem `json:"gallery"`
		pageFields
	} `json:"galleries"`
}

type galleryPhotosResponse struct {
	Gallery struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	} `json:"gallery"`
	Photos struct {
		Photo []flickr.PhotoListItem `json:"photo"`
		pageFields
	} `json:"photos"`
}

var galleriesListCmd = &cobra.Command{
	Use:   "list",
	Short: "List galleries",
	RunE: withAuth("galleries.list", func(ctx *CmdContext) error {
		params := paginationParams(ctx.Cmd, map[string]string{"user_id": "me"})
		var result galleriesListResponse
		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.galleries.getList", params, &result); err != nil {
			return ctx.apiFailure(err)
		}
		if ctx.App.JSON {
			return ctx.success(flatPageData("galleries", result.Galleries.Gallery, result.Galleries.pageFields))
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
		params := paginationParams(ctx.Cmd, map[string]string{"gallery_id": ctx.Args[0]})
		var result galleryPhotosResponse
		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.galleries.getPhotos", params, &result); err != nil {
			return ctx.apiFailure(err)
		}
		if ctx.App.JSON {
			photos := photoSummaries(result.Photos.Photo, false)
			if result.Photos.Photo == nil {
				photos = nil
			}
			data := flatPageData("photos", photos, result.Photos.pageFields)
			data["gallery"] = result.Gallery
			return ctx.success(data)
		}
		writePhotoLines(ctx, result.Photos.Photo)
		return nil
	}),
}

func init() {
	addPaginationFlags(galleriesListCmd)
	addPaginationFlags(galleriesPhotosCmd)

	galleriesCmd.AddCommand(galleriesListCmd)
	galleriesCmd.AddCommand(galleriesPhotosCmd)
}
