package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/flickr-cli/internal/flickr"
)

var favoritesCmd = &cobra.Command{
	Use:   "favorites",
	Short: "Manage favorite photos",
}

var favoritesListCmd = &cobra.Command{
	Use:   "list",
	Short: "List favorite photos",
	RunE: withAuth("favorites.list", func(ctx *CmdContext) error {
		params := paginationParams(ctx.Cmd, map[string]string{"user_id": "me"})
		var result flickr.PhotoListResponse
		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.favorites.getList", params, &result); err != nil {
			return ctx.apiFailure(err)
		}
		return renderFlatPhotoPage(ctx, "photos", result.Photos.Photo, pageFields{
			Page:    result.Photos.Page,
			Pages:   result.Photos.Pages,
			PerPage: result.Photos.PerPage,
			Total:   result.Photos.Total,
		})
	}),
}

var favoritesAddCmd = &cobra.Command{
	Use:   "add [photo-id]",
	Short: "Add a photo to favorites",
	Args:  cobra.ExactArgs(1),
	RunE: withAuth("favorites.add", func(ctx *CmdContext) error {
		photoID := ctx.Args[0]
		return ctx.runMutation(mutationSpec{
			Command:  "favorites.add",
			Method:   "flickr.favorites.add",
			Resource: map[string]any{"photo_id": photoID},
			PlanMsg:  fmt.Sprintf("Would add %s to favorites\n", photoID),
		}, func() (any, error) {
			if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.favorites.add", map[string]string{"photo_id": photoID}, nil); err != nil {
				return nil, ctx.apiFailure(err)
			}
			ctx.R.Human("Added %s to favorites\n", photoID)
			return map[string]any{"photo_id": photoID}, nil
		})
	}),
}

var favoritesRemoveCmd = &cobra.Command{
	Use:   "remove [photo-id]",
	Short: "Remove a photo from favorites",
	Args:  cobra.ExactArgs(1),
	RunE: withAuth("favorites.remove", func(ctx *CmdContext) error {
		photoID := ctx.Args[0]
		return ctx.runMutation(mutationSpec{
			Command:  "favorites.remove",
			Method:   "flickr.favorites.remove",
			Resource: map[string]any{"photo_id": photoID},
			PlanMsg:  fmt.Sprintf("Would remove %s from favorites\n", photoID),
		}, func() (any, error) {
			if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.favorites.remove", map[string]string{"photo_id": photoID}, nil); err != nil {
				return nil, ctx.apiFailure(err)
			}
			ctx.R.Human("Removed %s from favorites\n", photoID)
			return map[string]any{"photo_id": photoID}, nil
		})
	}),
}

func init() {
	addPaginationFlags(favoritesListCmd)

	favoritesCmd.AddCommand(favoritesListCmd)
	favoritesCmd.AddCommand(favoritesAddCmd)
	favoritesCmd.AddCommand(favoritesRemoveCmd)
}
