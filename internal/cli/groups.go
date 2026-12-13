package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/flickr-cli/internal/model"
	"github.com/thedavidweng/flickr-cli/internal/output"
)

var groupsCmd = &cobra.Command{
	Use:   "groups",
	Short: "Manage groups",
}

var groupsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List groups you belong to",
	RunE: withAuth("groups.list", func(ctx *CmdContext) error {
		page, _ := ctx.Cmd.Flags().GetInt("page")
		perPage, _ := ctx.Cmd.Flags().GetInt("per-page")

		params := map[string]string{
			"page":     fmt.Sprintf("%d", page),
			"per_page": fmt.Sprintf("%d", perPage),
		}

		var result struct {
			Groups struct {
				Group []struct {
					ID          string `json:"nsid"`
					Name        string `json:"name"`
					Description string `json:"description"`
					Members     int    `json:"members"`
					Privacy     int    `json:"privacy"`
				} `json:"group"`
				Page    int `json:"page"`
				Pages   int `json:"pages"`
				PerPage int `json:"perpage"`
				Total   int `json:"total"`
			} `json:"groups"`
		}

		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.groups.getList", params, &result); err != nil {
			return ctx.R.Failure(ctx.Meta, output.Errorf(model.ErrFlickrAPI, "%v", err))
		}

		if ctx.App.JSON {
			return ctx.R.Success(ctx.Meta, map[string]any{
				"groups": result.Groups.Group,
				"page":   result.Groups.Page,
				"pages":  result.Groups.Pages,
				"total":  result.Groups.Total,
			}, nil)
		}

		for _, g := range result.Groups.Group {
			ctx.R.Human("%s\t%s (%d members)\n", g.ID, g.Name, g.Members)
		}
		return nil
	}),
}

var groupsSearchCmd = &cobra.Command{
	Use:   "search [text]",
	Short: "Search for groups",
	Args:  cobra.ExactArgs(1),
	RunE: withAuth("groups.search", func(ctx *CmdContext) error {
		page, _ := ctx.Cmd.Flags().GetInt("page")
		perPage, _ := ctx.Cmd.Flags().GetInt("per-page")

		params := map[string]string{
			"text":     ctx.Args[0],
			"page":     fmt.Sprintf("%d", page),
			"per_page": fmt.Sprintf("%d", perPage),
		}

		var result struct {
			Groups struct {
				Group []struct {
					ID      string `json:"nsid"`
					Name    string `json:"name"`
					Members int    `json:"members"`
				} `json:"group"`
				Page    int `json:"page"`
				Pages   int `json:"pages"`
				PerPage int `json:"perpage"`
				Total   int `json:"total"`
			} `json:"groups"`
		}

		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.groups.search", params, &result); err != nil {
			return ctx.R.Failure(ctx.Meta, output.Errorf(model.ErrFlickrAPI, "%v", err))
		}

		if ctx.App.JSON {
			return ctx.R.Success(ctx.Meta, map[string]any{
				"groups": result.Groups.Group,
				"page":   result.Groups.Page,
				"pages":  result.Groups.Pages,
				"total":  result.Groups.Total,
			}, nil)
		}

		for _, g := range result.Groups.Group {
			ctx.R.Human("%s\t%s (%d members)\n", g.ID, g.Name, g.Members)
		}
		return nil
	}),
}

func init() {
	groupsListCmd.Flags().Int("page", 1, "page number")
	groupsListCmd.Flags().Int("per-page", 50, "items per page")
	groupsSearchCmd.Flags().Int("page", 1, "page number")
	groupsSearchCmd.Flags().Int("per-page", 50, "items per page")

	groupsCmd.AddCommand(groupsListCmd)
	groupsCmd.AddCommand(groupsSearchCmd)
}
