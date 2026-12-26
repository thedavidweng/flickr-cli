package cli

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/flickr-cli/internal/flickr"
	"github.com/thedavidweng/flickr-cli/internal/model"
)

var photosListCmd = &cobra.Command{
	Use:   "list",
	Short: "List your photos",
	RunE: withAuth("photos.list", func(ctx *CmdContext) error {
		params := paginationParams(ctx.Cmd, map[string]string{"user_id": "me"})
		var result flickr.PhotoListResponse
		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.people.getPhotos", params, &result); err != nil {
			return ctx.apiFailure(err)
		}
		return renderPhotoPage(ctx, result.Photos.Photo, pageFields{
			Page:    result.Photos.Page,
			Pages:   result.Photos.Pages,
			PerPage: result.Photos.PerPage,
			Total:   result.Photos.Total,
		}, false)
	}),
}

var photosSearchCmd = &cobra.Command{
	Use:   "search",
	Short: "Search photos",
	RunE: withAuth("photos.search", func(ctx *CmdContext) error {
		params := paginationParams(ctx.Cmd, nil)
		for flag, param := range map[string]string{
			"user-id":         "user_id",
			"text":            "text",
			"min-upload-date": "min_upload_date",
			"max-upload-date": "max_upload_date",
			"min-taken-date":  "min_taken_date",
			"max-taken-date":  "max_taken_date",
			"privacy":         "privacy_filter",
			"extras":          "extras",
		} {
			if value, _ := ctx.Cmd.Flags().GetString(flag); value != "" {
				params[param] = value
			}
		}
		for flag, param := range map[string]string{"tag": "tags", "machine-tag": "machine_tags"} {
			if values, _ := ctx.Cmd.Flags().GetStringSlice(flag); len(values) > 0 {
				params[param] = strings.Join(values, ",")
			}
		}

		var result flickr.PhotoSearchResponse
		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.photos.search", params, &result); err != nil {
			return ctx.apiFailure(err)
		}
		return renderPhotoPage(ctx, result.Photos.Photo, pageFields{
			Page:    result.Photos.Page,
			Pages:   result.Photos.Pages,
			PerPage: result.Photos.PerPage,
			Total:   result.Photos.Total,
		}, true)
	}),
}

type photoInfoResponse struct {
	Photo struct {
		ID          string            `json:"id"`
		Title       flickr.FlickrText `json:"title"`
		Description flickr.FlickrText `json:"description"`
		Owner       struct {
			NSID string `json:"nsid"`
		} `json:"owner"`
		Tags struct {
			Tag []struct {
				Raw string `json:"raw"`
			} `json:"tag"`
		} `json:"tags"`
	} `json:"photo"`
}

type photoSizesResponse struct {
	Sizes struct {
		Size []flickr.Size `json:"size"`
	} `json:"sizes"`
}

type photoContextsResponse struct {
	Set []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	} `json:"set"`
}

var photosShowCmd = &cobra.Command{
	Use:   "show [photo-id]",
	Short: "Show photo metadata",
	Args:  cobra.ExactArgs(1),
	RunE: withAuth("photos.show", func(ctx *CmdContext) error {
		photoID := ctx.Args[0]
		params := map[string]string{"photo_id": photoID}
		var infoResult photoInfoResponse
		var sizeResult photoSizesResponse
		var contextsResult photoContextsResponse
		var infoErr, sizesErr, contextsErr error

		callCtx, cancelCalls := context.WithCancel(ctx.Cmd.Context())
		defer cancelCalls()
		callInfo := func() {
			infoErr = ctx.Client.Call(callCtx, "flickr.photos.getInfo", params, &infoResult)
			if infoErr != nil {
				cancelCalls()
			}
		}
		callSizes := func() {
			sizesErr = ctx.Client.Call(callCtx, "flickr.photos.getSizes", params, &sizeResult)
		}
		callContexts := func() {
			contextsErr = ctx.Client.Call(callCtx, "flickr.photos.getAllContexts", params, &contextsResult)
		}

		var wg sync.WaitGroup
		if ctx.App.RequestInterval > 0 {
			callInfo()
			if infoErr == nil {
				wg.Add(2)
				go func() {
					defer wg.Done()
					callSizes()
				}()
				go func() {
					defer wg.Done()
					callContexts()
				}()
				wg.Wait()
			}
		} else {
			wg.Add(3)
			go func() {
				defer wg.Done()
				callInfo()
			}()
			go func() {
				defer wg.Done()
				callSizes()
			}()
			go func() {
				defer wg.Done()
				callContexts()
			}()
			wg.Wait()
		}

		if infoErr != nil {
			return ctx.failure(model.ErrFlickrAPI, "getInfo: %v", infoErr)
		}
		var warnings []string
		if sizesErr != nil {
			warnings = append(warnings, fmt.Sprintf("getSizes failed: %v", sizesErr))
		}
		if contextsErr != nil {
			warnings = append(warnings, fmt.Sprintf("getAllContexts failed: %v", contextsErr))
		}

		photo := map[string]any{
			"id":          infoResult.Photo.ID,
			"title":       infoResult.Photo.Title.Content,
			"description": infoResult.Photo.Description.Content,
			"owner":       infoResult.Photo.Owner.NSID,
		}
		tags := make([]string, len(infoResult.Photo.Tags.Tag))
		for i, tag := range infoResult.Photo.Tags.Tag {
			tags[i] = tag.Raw
		}
		photo["tags"] = tags

		if len(sizeResult.Sizes.Size) > 0 {
			sizes := make([]map[string]any, len(sizeResult.Sizes.Size))
			for i, size := range sizeResult.Sizes.Size {
				sizes[i] = map[string]any{
					"label":  size.Label,
					"width":  size.Width,
					"height": size.Height,
					"source": size.Source,
					"url":    size.URL,
				}
			}
			photo["sizes"] = sizes
		}
		if len(contextsResult.Set) > 0 {
			albums := make([]map[string]string, len(contextsResult.Set))
			for i, set := range contextsResult.Set {
				albums[i] = map[string]string{"id": set.ID, "title": set.Title}
			}
			photo["albums"] = albums
		}
		return ctx.success(photo, warnings)
	}),
}
