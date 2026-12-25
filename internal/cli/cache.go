package cli

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/flickr-cli/internal/cache"
	"github.com/thedavidweng/flickr-cli/internal/config"
	"github.com/thedavidweng/flickr-cli/internal/model"
)

var cacheCmd = &cobra.Command{
	Use:   "cache",
	Short: "Manage local cache",
}

func openProfileCache(profile string) (string, *cache.DB, error) {
	dbPath := config.DefaultCachePath(profile)
	db, err := cache.Open(dbPath, profile)
	return dbPath, db, err
}

var cacheSyncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Sync albums and photos to local cache",
	RunE: withAuth("cache.sync", func(ctx *CmdContext) error {
		albums, _ := ctx.Cmd.Flags().GetBool("albums")
		photos, _ := ctx.Cmd.Flags().GetBool("photos")

		_, db, err := openProfileCache(ctx.App.Profile)
		if err != nil {
			return ctx.failure(model.ErrCache, "opening cache: %v", err)
		}
		defer func() { _ = db.Close() }()

		result, err := cache.Sync(ctx.Cmd.Context(), db, ctx.Client, cache.SyncOptions{
			Albums: albums,
			Photos: photos,
		})
		if err != nil {
			return ctx.failure(model.ErrCache, "syncing cache: %v", err)
		}
		if ctx.App.JSON {
			return ctx.success(result)
		}

		ctx.R.Human("Synced %d albums and %d photos\n", result.AlbumsSynced, result.PhotosSynced)
		return nil
	}),
}

var cacheStatsCmd = &cobra.Command{
	Use:   "stats",
	Short: "Show cache statistics",
	RunE: withApp("cache.stats", func(ctx *CmdContext) error {
		dbPath, db, err := openProfileCache(ctx.App.Profile)
		if err != nil {
			return ctx.failure(model.ErrCache, "opening cache: %v", err)
		}
		defer func() { _ = db.Close() }()

		stats, err := db.Stats()
		if err != nil {
			return ctx.failure(model.ErrCache, "getting stats: %v", err)
		}
		fileSize, _ := cache.StatFile(dbPath)
		stats.Path = dbPath

		if ctx.App.JSON {
			return ctx.success(map[string]any{
				"path":       dbPath,
				"counts":     stats.Counts,
				"file_bytes": fileSize,
			})
		}

		ctx.R.Human("Cache path: %s\n", dbPath)
		ctx.R.Human("File size:  %d bytes\n", fileSize)
		ctx.R.Human("Albums:     %d\n", stats.Counts.Albums)
		ctx.R.Human("Photos:     %d\n", stats.Counts.Photos)
		ctx.R.Human("Checksums:  %d\n", stats.Counts.Checksums)
		ctx.R.Human("Jobs:       %d\n", stats.Counts.Jobs)
		return nil
	}),
}

var cacheCleanupCmd = &cobra.Command{
	Use:   "cleanup",
	Short: "Remove expired cache entries",
	RunE: withApp("cache.cleanup", func(ctx *CmdContext) error {
		olderThan, _ := ctx.Cmd.Flags().GetDuration("older-than")
		_, db, err := openProfileCache(ctx.App.Profile)
		if err != nil {
			return ctx.failure(model.ErrCache, "opening cache: %v", err)
		}
		defer func() { _ = db.Close() }()

		count, err := db.Cleanup(olderThan)
		if err != nil {
			return ctx.failure(model.ErrCache, "cleanup: %v", err)
		}
		if ctx.App.JSON {
			return ctx.success(map[string]any{"removed": count})
		}

		ctx.R.Human("Removed %d entries older than %s\n", count, olderThan)
		return nil
	}),
}

func init() {
	cacheSyncCmd.Flags().Bool("albums", true, "sync albums")
	cacheSyncCmd.Flags().Bool("photos", false, "sync photos")
	cacheCleanupCmd.Flags().Duration("older-than", 720*time.Hour, "remove entries older than")

	cacheCmd.AddCommand(cacheSyncCmd)
	cacheCmd.AddCommand(cacheStatsCmd)
	cacheCmd.AddCommand(cacheCleanupCmd)
}
