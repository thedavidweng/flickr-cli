package cli

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/flickr-cli/internal/flickr"
	"github.com/thedavidweng/flickr-cli/internal/model"
)

var albumsCmd = &cobra.Command{
	Use:   "albums",
	Short: "Manage Flickr albums/photosets",
}

func albumFromPhotoset(ps *flickr.PhotosetListItem) model.Album {
	return model.Album{
		ID:             ps.ID,
		Title:          ps.Title.Content,
		Description:    ps.Description.Content,
		PhotoCount:     ps.Photos,
		PrimaryPhotoID: ps.PrimaryPhotoID,
		CreatedAt:      ps.DateCreate,
		UpdatedAt:      ps.DateUpdate,
	}
}

var albumsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List albums",
	RunE: withAuth("albums.list", func(ctx *CmdContext) error {
		sortBy, _ := ctx.Cmd.Flags().GetString("sort")
		params := paginationParams(ctx.Cmd, map[string]string{"user_id": "me"})

		var result flickr.PhotosetListResponse
		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.photosets.getList", params, &result); err != nil {
			return ctx.apiFailure(err)
		}

		albums := make([]model.Album, len(result.Photosets.Photoset))
		for i := range result.Photosets.Photoset {
			albums[i] = albumFromPhotoset(&result.Photosets.Photoset[i])
		}
		switch sortBy {
		case "title":
			sort.Slice(albums, func(i, j int) bool { return albums[i].Title < albums[j].Title })
		case "created":
			sort.Slice(albums, func(i, j int) bool { return albums[i].CreatedAt < albums[j].CreatedAt })
		case "updated":
			sort.Slice(albums, func(i, j int) bool { return albums[i].UpdatedAt < albums[j].UpdatedAt })
		case "count":
			sort.Slice(albums, func(i, j int) bool { return albums[i].PhotoCount > albums[j].PhotoCount })
		}

		if ctx.App.JSON {
			return ctx.success(nestedPageData(albums, pageFields{
				Page:    result.Photosets.Page,
				Pages:   result.Photosets.Pages,
				PerPage: result.Photosets.PerPage,
				Total:   result.Photosets.Total,
			}))
		}

		tw := outputTable(ctx, "ID", "Title", "Photos")
		for _, a := range albums {
			tw.Row(a.ID, a.Title, fmt.Sprintf("%d", a.PhotoCount))
		}
		return tw.Flush()
	}),
}

var albumsShowCmd = &cobra.Command{
	Use:   "show [album-id]",
	Short: "Show album metadata",
	Args:  cobra.ExactArgs(1),
	RunE: withAuth("albums.show", func(ctx *CmdContext) error {
		var result struct {
			Photoset flickr.PhotosetListItem `json:"photoset"`
		}
		params := map[string]string{"photoset_id": ctx.Args[0]}
		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.photosets.getInfo", params, &result); err != nil {
			return ctx.apiFailure(err)
		}

		album := albumFromPhotoset(&result.Photoset)
		if ctx.App.JSON {
			return ctx.success(album)
		}

		ctx.R.Human("ID:          %s\n", album.ID)
		ctx.R.Human("Title:       %s\n", album.Title)
		ctx.R.Human("Description: %s\n", album.Description)
		ctx.R.Human("Photos:      %d\n", album.PhotoCount)
		ctx.R.Human("Created:     %s\n", album.CreatedAt)
		ctx.R.Human("Updated:     %s\n", album.UpdatedAt)
		return nil
	}),
}

var albumsPhotosCmd = &cobra.Command{
	Use:   "photos [album-id]",
	Short: "List photos in an album",
	Args:  cobra.ExactArgs(1),
	RunE: withAuth("albums.photos", func(ctx *CmdContext) error {
		params := paginationParams(ctx.Cmd, map[string]string{"photoset_id": ctx.Args[0]})
		var result flickr.PhotosetGetPhotosResponse
		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.photosets.getPhotos", params, &result); err != nil {
			return ctx.apiFailure(err)
		}
		return renderPhotoPage(ctx, result.Photoset.Photo, pageFields{
			Page:    result.Photoset.Page,
			Pages:   result.Photoset.Pages,
			PerPage: result.Photoset.PerPage,
			Total:   result.Photoset.Total,
		}, false)
	}),
}

func init() {
	addPaginationFlags(albumsListCmd)
	albumsListCmd.Flags().String("sort", "title", "sort by: title|created|updated|count")

	addPaginationFlags(albumsPhotosCmd)
	albumsPhotosCmd.Flags().String("privacy", "", "privacy level filter")
	albumsPhotosCmd.Flags().String("extras", "", "extra fields CSV")

	albumsCmd.AddCommand(albumsListCmd)
	albumsCmd.AddCommand(albumsShowCmd)
	albumsCmd.AddCommand(albumsPhotosCmd)
}
