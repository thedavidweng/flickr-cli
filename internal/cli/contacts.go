package cli

import (
	"github.com/spf13/cobra"
)

var contactsCmd = &cobra.Command{
	Use:   "contacts",
	Short: "Manage contacts",
}

type contactListItem struct {
	ID       string `json:"nsid"`
	Username string `json:"username"`
	RealName string `json:"realname"`
	Friend   bool   `json:"friend"`
	Family   bool   `json:"family"`
}

type contactsListResponse struct {
	Contacts struct {
		Contact []contactListItem `json:"contact"`
		pageFields
	} `json:"contacts"`
}

var contactsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List your contacts",
	RunE: withAuth("contacts.list", func(ctx *CmdContext) error {
		params := paginationParams(ctx.Cmd, nil)
		var result contactsListResponse
		if err := ctx.Client.Call(ctx.Cmd.Context(), "flickr.contacts.getList", params, &result); err != nil {
			return ctx.apiFailure(err)
		}
		if ctx.App.JSON {
			return ctx.success(flatPageData("contacts", result.Contacts.Contact, result.Contacts.pageFields))
		}
		for _, c := range result.Contacts.Contact {
			ctx.R.Human("%s\t%s\n", c.ID, c.RealName)
		}
		return nil
	}),
}

func init() {
	addPaginationFlags(contactsListCmd)

	contactsCmd.AddCommand(contactsListCmd)
}
