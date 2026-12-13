package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/thedavidweng/flickr-cli/internal/model"
	"github.com/thedavidweng/flickr-cli/internal/output"
)

var contactsCmd = &cobra.Command{
	Use:   "contacts",
	Short: "Manage contacts",
}

var contactsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List your contacts",
	RunE: withAuth("contacts.list", func(ctx *CmdContext) error {
		page, _ := ctx.Cmd.Flags().GetInt("page")
		perPage, _ := ctx.Cmd.Flags().GetInt("per-page")

		params := map[string]string{
			"page":     fmt.Sprintf("%d", page),
			"per_page": fmt.Sprintf("%d", perPage),
		}

		var result struct {
			Contacts struct {
				Contact []struct {
					ID       string `json:"nsid"`
					Username string `json:"username"`
					RealName string `json:"realname"`
					Friend   bool   `json:"friend"`
					Family   bool   `json:"family"`
				} `json:"contact"`
				Page    int `json:"page"`
				Pages   int `json:"pages"`
				PerPage int `json:"perpage"`
				Total   int `json:"total"`
			} `json:"contacts"`
		}

		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.contacts.getList", params, &result); err != nil {
			return ctx.R.Failure(ctx.Meta, output.Errorf(model.ErrFlickrAPI, "%v", err))
		}

		if ctx.App.JSON {
			return ctx.R.Success(ctx.Meta, map[string]any{
				"contacts": result.Contacts.Contact,
				"page":     result.Contacts.Page,
				"pages":    result.Contacts.Pages,
				"total":    result.Contacts.Total,
			}, nil)
		}

		for _, c := range result.Contacts.Contact {
			ctx.R.Human("%s\t%s\n", c.ID, c.RealName)
		}
		return nil
	}),
}

func init() {
	contactsListCmd.Flags().Int("page", 1, "page number")
	contactsListCmd.Flags().Int("per-page", 50, "items per page")

	contactsCmd.AddCommand(contactsListCmd)
}
