package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/flickr-cli/internal/checksum"
	"github.com/thedavidweng/flickr-cli/internal/flickr"
	"github.com/thedavidweng/flickr-cli/internal/model"
	"github.com/thedavidweng/flickr-cli/internal/output"
)

var checksumsCmd = &cobra.Command{
	Use:   "checksums",
	Short: "Manage photo checksums",
}

var checksumsAddCmd = &cobra.Command{
	Use:   "add",
	Short: "Add checksum machine tags to photos",
	RunE: withAuth("checksums.add", func(ctx *CmdContext) error {
		if ctx.App.ReadOnly {
			return ctx.R.Failure(ctx.Meta, output.ErrorWithDetails(
				model.ErrReadOnlyViolation,
				"Operation blocked by --read-only flag",
				map[string]any{"command": "checksums.add", "flag": "--read-only"},
			))
		}

		hashAlgo, _ := ctx.Cmd.Flags().GetString("hash")
		userID, _ := ctx.Cmd.Flags().GetString("user-id")
		force, _ := ctx.Cmd.Flags().GetBool("force")
		tmpDir, _ := ctx.Cmd.Flags().GetString("tmp-dir")
		page, _ := ctx.Cmd.Flags().GetInt("page")
		perPage, _ := ctx.Cmd.Flags().GetInt("per-page")

		tagger := &checksum.Tagger{API: ctx.Client, HTTP: ctx.Client.HTTP}
		result, err := tagger.Add(ctx.Cmd.Context(), &checksum.AddOptions{
			HashAlgo: hashAlgo,
			UserID:   userID,
			Force:    force,
			TmpDir:   tmpDir,
			Page:     page,
			PerPage:  perPage,
			DryRun:   ctx.App.DryRun,
		})
		if err != nil {
			if err := checksum.ValidateAlgorithm(hashAlgo); err != nil {
				return ctx.failure(model.ErrValidationFailed, "%v", err)
			}
			return ctx.apiFailure(err)
		}

		var warnings []string
		if result.Skipped > 0 {
			warnings = append(warnings, fmt.Sprintf("%d photo(s) already had checksum tags", result.Skipped))
		}
		if result.Failed > 0 {
			warnings = append(warnings, fmt.Sprintf("%d photo(s) failed", result.Failed))
		}
		return ctx.success(result, warnings)
	}),
}

var checksumsVerifyCmd = &cobra.Command{
	Use:   "verify",
	Short: "Verify checksums against original files",
	RunE: withAuth("checksums.verify", func(ctx *CmdContext) error {
		tmpDir, _ := ctx.Cmd.Flags().GetString("tmp-dir")
		page, _ := ctx.Cmd.Flags().GetInt("page")
		perPage, _ := ctx.Cmd.Flags().GetInt("per-page")

		verifier := &checksum.Verifier{API: ctx.Client, HTTP: ctx.Client.HTTP}
		report, err := verifier.Verify(ctx.Cmd.Context(), checksum.VerifyOptions{
			TmpDir:  tmpDir,
			Page:    page,
			PerPage: perPage,
		})
		if err != nil {
			return ctx.apiFailure(err)
		}

		var warnings []string
		if report.Summary.Mismatch > 0 {
			warnings = append(warnings, fmt.Sprintf("%d photo(s) have mismatched checksums", report.Summary.Mismatch))
		}
		if report.Summary.Failed > 0 {
			warnings = append(warnings, fmt.Sprintf("%d photo(s) could not be verified", report.Summary.Failed))
		}
		return ctx.success(report, warnings)
	}),
}

var checksumsSearchCmd = &cobra.Command{
	Use:   "search [checksum]",
	Short: "Search photos by checksum",
	Args:  cobra.ExactArgs(1),
	RunE: withClient("checksums.search", func(ctx *CmdContext) error {
		userID, _ := ctx.Cmd.Flags().GetString("user-id")
		params := paginationParams(ctx.Cmd, map[string]string{
			"machine_tags": fmt.Sprintf("checksum:*=%s", ctx.Args[0]),
		})
		if userID != "" {
			params["user_id"] = userID
		}

		var result flickr.PhotoListResponse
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

func init() {
	checksumsAddCmd.Flags().String("hash", "md5", "hash algorithm: md5|sha1")
	checksumsAddCmd.Flags().String("user-id", "me", "user ID or 'me'")
	checksumsAddCmd.Flags().Bool("force", false, "recompute even when tag exists")
	checksumsAddCmd.Flags().String("tmp-dir", "", "temporary directory for downloads")
	addPaginationFlags(checksumsAddCmd)

	checksumsVerifyCmd.Flags().String("tmp-dir", "", "temporary directory for downloads")
	addPaginationFlags(checksumsVerifyCmd)

	checksumsSearchCmd.Flags().String("user-id", "", "user ID or 'me'")
	addPaginationFlags(checksumsSearchCmd)

	checksumsCmd.AddCommand(checksumsAddCmd)
	checksumsCmd.AddCommand(checksumsVerifyCmd)
	checksumsCmd.AddCommand(checksumsSearchCmd)
}
