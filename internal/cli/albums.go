package cli

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/flickr-cli/internal/model"
	"github.com/thedavidweng/flickr-cli/internal/output"
)

var albumsCmd = &cobra.Command{
	Use:   "albums",
	Short: "Manage Flickr albums/photosets",
}

var albumsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List albums",
	RunE: withAuth("albums.list", func(ctx *CmdContext) error {
		page, _ := ctx.Cmd.Flags().GetInt("page")
		perPage, _ := ctx.Cmd.Flags().GetInt("per-page")
		sortBy, _ := ctx.Cmd.Flags().GetString("sort")

		params := map[string]string{
			"user_id":  "me",
			"page":     fmt.Sprintf("%d", page),
			"per_page": fmt.Sprintf("%d", perPage),
		}

		var result struct {
			Photosets struct {
				Photoset []struct {
					ID    string `json:"id"`
					Title struct {
						Content string `json:"_content"`
					} `json:"title"`
					Description struct {
						Content string `json:"_content"`
					} `json:"description"`
					Photos         int    `json:"photos"`
					PrimaryPhotoID string `json:"primary_photo_id"`
					DateCreate     string `json:"date_create"`
					DateUpdate     string `json:"date_update"`
				} `json:"photoset"`
				Page    int `json:"page"`
				Pages   int `json:"pages"`
				PerPage int `json:"perpage"`
				Total   int `json:"total"`
			} `json:"photosets"`
		}

		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.photosets.getList", params, &result); err != nil {
			return ctx.R.Failure(ctx.Meta, output.Errorf(model.ErrFlickrAPI, "%v", err))
		}

		albums := make([]model.Album, len(result.Photosets.Photoset))
		for i, ps := range result.Photosets.Photoset {
			albums[i] = model.Album{
				ID:             ps.ID,
				Title:          ps.Title.Content,
				Description:    ps.Description.Content,
				PhotoCount:     ps.Photos,
				PrimaryPhotoID: ps.PrimaryPhotoID,
				CreatedAt:      ps.DateCreate,
				UpdatedAt:      ps.DateUpdate,
			}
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
			return ctx.R.Success(ctx.Meta, map[string]any{
				"items": albums,
				"pagination": map[string]any{
					"page":     result.Photosets.Page,
					"pages":    result.Photosets.Pages,
					"per_page": result.Photosets.PerPage,
					"total":    result.Photosets.Total,
				},
			}, nil)
		}

		tw := output.NewTableWriter(ctx.R.Out)
		tw.Header("ID", "Title", "Photos")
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
		albumID := ctx.Args[0]
		params := map[string]string{
			"photoset_id": albumID,
		}

		var result struct {
			Photoset struct {
				ID    string `json:"id"`
				Title struct {
					Content string `json:"_content"`
				} `json:"title"`
				Description struct {
					Content string `json:"_content"`
				} `json:"description"`
				Photos         int    `json:"photos"`
				PrimaryPhotoID string `json:"primary_photo_id"`
				DateCreate     string `json:"date_create"`
				DateUpdate     string `json:"date_update"`
			} `json:"photoset"`
		}

		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.photosets.getInfo", params, &result); err != nil {
			return ctx.R.Failure(ctx.Meta, output.Errorf(model.ErrFlickrAPI, "%v", err))
		}

		album := model.Album{
			ID:             result.Photoset.ID,
			Title:          result.Photoset.Title.Content,
			Description:    result.Photoset.Description.Content,
			PhotoCount:     result.Photoset.Photos,
			PrimaryPhotoID: result.Photoset.PrimaryPhotoID,
			CreatedAt:      result.Photoset.DateCreate,
			UpdatedAt:      result.Photoset.DateUpdate,
		}

		if ctx.App.JSON {
			return ctx.R.Success(ctx.Meta, album, nil)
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
		albumID := ctx.Args[0]
		page, _ := ctx.Cmd.Flags().GetInt("page")
		perPage, _ := ctx.Cmd.Flags().GetInt("per-page")

		params := map[string]string{
			"photoset_id": albumID,
			"page":        fmt.Sprintf("%d", page),
			"per_page":    fmt.Sprintf("%d", perPage),
		}

		var result struct {
			Photoset struct {
				Photo []struct {
					ID    string `json:"id"`
					Title string `json:"title"`
				} `json:"photo"`
				Page    int `json:"page"`
				Pages   int `json:"pages"`
				PerPage int `json:"perpage"`
				Total   int `json:"total"`
			} `json:"photoset"`
		}

		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.photosets.getPhotos", params, &result); err != nil {
			return ctx.R.Failure(ctx.Meta, output.Errorf(model.ErrFlickrAPI, "%v", err))
		}

		photos := make([]model.PhotoSummary, len(result.Photoset.Photo))
		for i, p := range result.Photoset.Photo {
			photos[i] = model.PhotoSummary{
				ID:    p.ID,
				Title: p.Title,
			}
		}

		if ctx.App.JSON {
			return ctx.R.Success(ctx.Meta, map[string]any{
				"items": photos,
				"pagination": map[string]any{
					"page":     result.Photoset.Page,
					"pages":    result.Photoset.Pages,
					"per_page": result.Photoset.PerPage,
					"total":    result.Photoset.Total,
				},
			}, nil)
		}

		tw := output.NewTableWriter(ctx.R.Out)
		tw.Header("ID", "Title")
		for _, p := range photos {
			tw.Row(p.ID, p.Title)
		}
		return tw.Flush()
	}),
}

func init() {
	albumsListCmd.Flags().Int("page", 1, "page number")
	albumsListCmd.Flags().Int("per-page", 50, "items per page")
	albumsListCmd.Flags().String("sort", "title", "sort by: title|created|updated|count")

	albumsPhotosCmd.Flags().Int("page", 1, "page number")
	albumsPhotosCmd.Flags().Int("per-page", 50, "items per page")
	albumsPhotosCmd.Flags().String("privacy", "", "privacy level filter")
	albumsPhotosCmd.Flags().String("extras", "", "extra fields CSV")

	albumsCmd.AddCommand(albumsListCmd)
	albumsCmd.AddCommand(albumsShowCmd)
	albumsCmd.AddCommand(albumsPhotosCmd)
}
