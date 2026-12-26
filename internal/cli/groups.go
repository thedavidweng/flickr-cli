package cli

import (
	"github.com/spf13/cobra"
)

var groupsCmd = &cobra.Command{
	Use:   "groups",
	Short: "Manage groups",
}

type groupListItem struct {
	ID          string `json:"nsid"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Members     int    `json:"members"`
	Privacy     int    `json:"privacy"`
}

type groupSearchItem struct {
	ID      string `json:"nsid"`
	Name    string `json:"name"`
	Members int    `json:"members"`
}

type groupsListResponse struct {
	Groups struct {
		Group []groupListItem `json:"group"`
		pageFields
	} `json:"groups"`
}

type groupsSearchResponse struct {
	Groups struct {
		Group []groupSearchItem `json:"group"`
		pageFields
	} `json:"groups"`
}

var groupsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List groups you belong to",
	RunE: withAuth("groups.list", func(ctx *CmdContext) error {
		params := paginationParams(ctx.Cmd, nil)
		var result groupsListResponse
		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.groups.getList", params, &result); err != nil {
			return ctx.apiFailure(err)
		}
		if ctx.App.JSON {
			return ctx.success(flatPageData("groups", result.Groups.Group, result.Groups.pageFields))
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
		params := paginationParams(ctx.Cmd, map[string]string{"text": ctx.Args[0]})
		var result groupsSearchResponse
		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.groups.search", params, &result); err != nil {
			return ctx.apiFailure(err)
		}
		if ctx.App.JSON {
			return ctx.success(flatPageData("groups", result.Groups.Group, result.Groups.pageFields))
		}
		for _, g := range result.Groups.Group {
			ctx.R.Human("%s\t%s (%d members)\n", g.ID, g.Name, g.Members)
		}
		return nil
	}),
}

func init() {
	addPaginationFlags(groupsListCmd)
	addPaginationFlags(groupsSearchCmd)

	groupsCmd.AddCommand(groupsListCmd)
	groupsCmd.AddCommand(groupsSearchCmd)
}
