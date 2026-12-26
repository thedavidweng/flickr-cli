package cli

import (
	"fmt"
	"strings"
	"sync"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/flickr-cli/internal/flickr"
	"github.com/thedavidweng/flickr-cli/internal/model"
	"github.com/thedavidweng/flickr-cli/internal/output"
)

var albumsCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a new album",
	RunE: withAuth("albums.create", func(ctx *CmdContext) error {
		title, _ := ctx.Cmd.Flags().GetString("title")
		description, _ := ctx.Cmd.Flags().GetString("description")
		primaryPhotoID, _ := ctx.Cmd.Flags().GetString("primary-photo-id")

		if title == "" {
			return ctx.R.Failure(ctx.Meta, output.Errorf(model.ErrValidationFailed, "title is required"))
		}
		if primaryPhotoID == "" {
			return ctx.R.Failure(ctx.Meta, output.Errorf(model.ErrValidationFailed, "primary-photo-id is required"))
		}

		return ctx.runMutation(mutationSpec{
			Command:  "albums.create",
			Method:   "flickr.photosets.create",
			Resource: map[string]any{"title": title, "primary_photo_id": primaryPhotoID},
			PlanMsg:  fmt.Sprintf("Would create album %q with primary photo %s\n", title, primaryPhotoID),
			PlanData: map[string]any{"title": title, "primary_photo_id": primaryPhotoID},
		}, func() (any, error) {
			params := map[string]string{"title": title, "primary_photo_id": primaryPhotoID}
			if description != "" {
				params["description"] = description
			}
			var result struct {
				Photoset struct {
					ID string `json:"id"`
				} `json:"photoset"`
				Stat string `json:"stat"`
			}
			if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.photosets.create", params, &result); err != nil {
				return nil, ctx.R.Failure(ctx.Meta, output.Errorf(model.ErrFlickrAPI, "%v", err))
			}
			ctx.R.Human("Created album %s\n", result.Photoset.ID)
			return map[string]any{"id": result.Photoset.ID, "title": title}, nil
		})
	}),
}

var albumsUpdateCmd = &cobra.Command{
	Use:   "update [album-id]",
	Short: "Update album metadata",
	Args:  cobra.ExactArgs(1),
	RunE: withAuth("albums.update", func(ctx *CmdContext) error {
		albumID := ctx.Args[0]
		title, _ := ctx.Cmd.Flags().GetString("title")
		description, _ := ctx.Cmd.Flags().GetString("description")
		primaryPhotoID, _ := ctx.Cmd.Flags().GetString("primary-photo-id")

		return ctx.runMutation(mutationSpec{
			Command:  "albums.update",
			Method:   "flickr.photosets.editMeta",
			Resource: map[string]any{"album_id": albumID},
			PlanMsg:  fmt.Sprintf("Would update album %s\n", albumID),
			PlanData: map[string]any{"id": albumID},
		}, func() (any, error) {
			params := map[string]string{"photoset_id": albumID}
			if title != "" {
				params["title"] = title
			}
			if description != "" {
				params["description"] = description
			}
			if primaryPhotoID != "" {
				params["primary_photo_id"] = primaryPhotoID
			}
			if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.photosets.editMeta", params, nil); err != nil {
				return nil, ctx.R.Failure(ctx.Meta, output.Errorf(model.ErrFlickrAPI, "%v", err))
			}
			ctx.R.Human("Updated album %s\n", albumID)
			return map[string]any{"id": albumID}, nil
		})
	}),
}

var albumsDeleteCmd = &cobra.Command{
	Use:   "delete [album-id]",
	Short: "Delete an album",
	Args:  cobra.ExactArgs(1),
	RunE: withAuth("albums.delete", func(ctx *CmdContext) error {
		albumID := ctx.Args[0]
		return ctx.runMutation(mutationSpec{
			Command:  "albums.delete",
			Method:   "flickr.photosets.delete",
			Resource: map[string]any{"album_id": albumID},
			PlanMsg:  fmt.Sprintf("Would delete album %s\n", albumID),
			PlanData: map[string]any{"id": albumID},
		}, func() (any, error) {
			if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.photosets.delete", map[string]string{"photoset_id": albumID}, nil); err != nil {
				return nil, ctx.R.Failure(ctx.Meta, output.Errorf(model.ErrFlickrAPI, "%v", err))
			}
			ctx.R.Human("Deleted album %s\n", albumID)
			return map[string]any{"id": albumID}, nil
		})
	}),
}

var albumsAddPhotosCmd = &cobra.Command{
	Use:   "add-photos [album-id]",
	Short: "Add photos to an album",
	Args:  cobra.ExactArgs(1),
	RunE: withAuth("albums.add-photos", func(ctx *CmdContext) error {
		photoIDs, _ := ctx.Cmd.Flags().GetStringSlice("photo-id")
		return runAlbumPhotoBatch(ctx, ctx.Args[0], photoIDs, &albumPhotoBatchSpec{
			command:       "albums.add-photos",
			method:        "flickr.photosets.addPhoto",
			action:        "add",
			done:          "Added",
			preposition:   "to",
			resultKey:     "added",
			preserveOrder: true,
			mutate: func(ctx *CmdContext, albumID, photoID string) error {
				return ctx.Client.AddToAlbum(ctx.Cmd.Context(), albumID, photoID)
			},
		})
	}),
}

var albumsRemovePhotosCmd = &cobra.Command{
	Use:   "remove-photos [album-id]",
	Short: "Remove photos from an album",
	Args:  cobra.ExactArgs(1),
	RunE: withAuth("albums.remove-photos", func(ctx *CmdContext) error {
		photoIDs, _ := ctx.Cmd.Flags().GetStringSlice("photo-id")
		return runAlbumPhotoBatch(ctx, ctx.Args[0], photoIDs, &albumPhotoBatchSpec{
			command:     "albums.remove-photos",
			method:      "flickr.photosets.removePhoto",
			action:      "remove",
			done:        "Removed",
			preposition: "from",
			resultKey:   "removed",
			mutate: func(ctx *CmdContext, albumID, photoID string) error {
				params := map[string]string{"photoset_id": albumID, "photo_id": photoID}
				return ctx.Client.Call(ctx.Cmd.Context(), "flickr.photosets.removePhoto", params, nil)
			},
		})
	}),
}

type albumPhotoBatchSpec struct {
	command       string
	method        string
	action        string
	done          string
	preposition   string
	resultKey     string
	preserveOrder bool
	mutate        func(ctx *CmdContext, albumID, photoID string) error
}

func runAlbumPhotoBatch(ctx *CmdContext, albumID string, photoIDs []string, spec *albumPhotoBatchSpec) error {
	if len(photoIDs) == 0 {
		return ctx.R.Failure(ctx.Meta, output.Errorf(model.ErrValidationFailed, "--photo-id is required"))
	}
	return ctx.runMutation(mutationSpec{
		Command:  spec.command,
		Method:   spec.method,
		Resource: map[string]any{"album_id": albumID, "photo_ids": photoIDs},
		PlanMsg:  fmt.Sprintf("Would %s %d photos %s album %s\n", spec.action, len(photoIDs), spec.preposition, albumID),
		PlanData: map[string]any{"album_id": albumID, "photo_ids": photoIDs},
	}, func() (any, error) {
		type job struct {
			index   int
			photoID string
		}
		results := make([]error, len(photoIDs))
		jobs := make(chan job)
		var wg sync.WaitGroup
		for range max(ctx.App.Concurrency, 1) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := range jobs {
					results[j.index] = spec.mutate(ctx, albumID, j.photoID)
				}
			}()
		}
		for i, photoID := range photoIDs {
			jobs <- job{index: i, photoID: photoID}
		}
		close(jobs)
		wg.Wait()

		var changed []string
		var errs []map[string]any
		for i, err := range results {
			if err != nil {
				errs = append(errs, map[string]any{"photo_id": photoIDs[i], "error": err.Error()})
			} else {
				changed = append(changed, photoIDs[i])
			}
		}
		var orderErr error
		if spec.preserveOrder && ctx.App.Concurrency > 1 && len(changed) > 1 {
			orderErr = reorderAddedAlbumPhotos(ctx, albumID, changed)
		}
		if len(errs) > 0 || orderErr != nil {
			message := fmt.Sprintf("failed to %s %d photos", spec.action, len(errs))
			details := map[string]any{spec.resultKey: changed, "errors": errs}
			if orderErr != nil {
				details["order_error"] = orderErr.Error()
				if len(errs) == 0 {
					message = fmt.Sprintf("failed to preserve album photo order: %v", orderErr)
				} else {
					message = fmt.Sprintf("failed to %s %d photos and preserve album photo order", spec.action, len(errs))
				}
			}
			ctx.R.Human("%s %d/%d photos %s album %s\n", spec.done, len(changed), len(photoIDs), spec.preposition, albumID)
			return nil, ctx.R.Failure(ctx.Meta, output.ErrorWithDetails(
				model.ErrFlickrAPI,
				message,
				details,
			))
		}
		ctx.R.Human("%s %d photos %s album %s\n", spec.done, len(changed), spec.preposition, albumID)
		return map[string]any{"album_id": albumID, spec.resultKey: changed}, nil
	})
}

// reorderAddedAlbumPhotos restores the requested order of newly added photos
// without moving photos that were already in the album. Flickr's reorderPhotos
// places every photo omitted from photo_ids at the end of the album.
func reorderAddedAlbumPhotos(ctx *CmdContext, albumID string, added []string) error {
	current, err := listAlbumPhotoIDs(ctx, albumID)
	if err != nil {
		return err
	}
	addedSet := make(map[string]struct{}, len(added))
	for _, id := range added {
		addedSet[id] = struct{}{}
	}
	ordered := make([]string, 0, len(current)+len(added))
	seen := make(map[string]struct{}, len(current))
	for _, id := range current {
		if _, isAdded := addedSet[id]; isAdded {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ordered = append(ordered, id)
	}
	ordered = append(ordered, added...)
	params := map[string]string{"photoset_id": albumID, "photo_ids": strings.Join(ordered, ",")}
	return ctx.Client.Call(ctx.Cmd.Context(), "flickr.photosets.reorderPhotos", params, nil)
}

func listAlbumPhotoIDs(ctx *CmdContext, albumID string) ([]string, error) {
	var ids []string
	page := 1
	for {
		params := map[string]string{
			"photoset_id": albumID,
			"per_page":    "500",
			"page":        fmt.Sprintf("%d", page),
		}
		var result flickr.PhotosetGetPhotosResponse
		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.photosets.getPhotos", params, &result); err != nil {
			return nil, err
		}
		for i := range result.Photoset.Photo {
			ids = append(ids, result.Photoset.Photo[i].ID)
		}
		if result.Photoset.Pages == 0 || page >= result.Photoset.Pages {
			break
		}
		page++
	}
	return ids, nil
}

func init() {
	albumsCreateCmd.Flags().String("title", "", "album title (required)")
	albumsCreateCmd.Flags().String("description", "", "album description")
	albumsCreateCmd.Flags().String("primary-photo-id", "", "primary photo ID (required by Flickr)")

	albumsUpdateCmd.Flags().String("title", "", "album title")
	albumsUpdateCmd.Flags().String("description", "", "album description")
	albumsUpdateCmd.Flags().String("primary-photo-id", "", "primary photo ID")

	albumsAddPhotosCmd.Flags().StringSlice("photo-id", nil, "photo ID to add (repeatable, required)")
	albumsRemovePhotosCmd.Flags().StringSlice("photo-id", nil, "photo ID to remove (repeatable, required)")

	albumsCmd.AddCommand(albumsCreateCmd)
	albumsCmd.AddCommand(albumsUpdateCmd)
	albumsCmd.AddCommand(albumsDeleteCmd)
	albumsCmd.AddCommand(albumsAddPhotosCmd)
	albumsCmd.AddCommand(albumsRemovePhotosCmd)
}
