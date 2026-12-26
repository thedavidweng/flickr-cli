package cli

import (
	"encoding/json"

	"github.com/spf13/cobra"
)

var apiCmd = &cobra.Command{
	Use:   "api",
	Short: "Direct Flickr API access",
}

func decodeAPIResult(result json.RawMessage) any {
	var resp any
	_ = json.Unmarshal(result, &resp)
	return resp
}

var apiCallCmd = &cobra.Command{
	Use:   "call [method]",
	Short: "Call a Flickr API method",
	Args:  cobra.ExactArgs(1),
	RunE: withClient("api.call", func(ctx *CmdContext) error {
		method := ctx.Args[0]
		params, _ := ctx.Cmd.Flags().GetStringToString("param")
		raw, _ := ctx.Cmd.Flags().GetBool("raw")
		authMode, _ := ctx.Cmd.Flags().GetString("auth")

		if authMode == "required" {
			if err := requireAuth(&ctx.R, ctx.Meta, ctx.Client); err != nil {
				return err
			}
		}
		if authMode == "none" {
			ctx.Client.OAuthToken = ""
			ctx.Client.OAuthSecret = ""
		}

		result, err := ctx.Client.CallRaw(ctx.Cmd.Context(), method, params)
		if err != nil {
			return ctx.apiFailure(err)
		}
		if raw {
			return ctx.success(map[string]any{"raw": decodeAPIResult(result)})
		}
		return ctx.success(map[string]any{"response": decodeAPIResult(result)})
	}),
}

var apiMethodsCmd = &cobra.Command{
	Use:   "methods",
	Short: "List available API methods",
	RunE: withClient("api.methods", func(ctx *CmdContext) error {
		result, err := ctx.Client.GetMethods(ctx.Cmd.Context())
		if err != nil {
			return ctx.apiFailure(err)
		}
		return ctx.success(decodeAPIResult(result))
	}),
}

var apiMethodInfoCmd = &cobra.Command{
	Use:   "method-info [method]",
	Short: "Show method parameters and documentation",
	Args:  cobra.ExactArgs(1),
	RunE: withClient("api.method-info", func(ctx *CmdContext) error {
		result, err := ctx.Client.GetMethodInfo(ctx.Cmd.Context(), ctx.Args[0])
		if err != nil {
			return ctx.apiFailure(err)
		}
		return ctx.success(decodeAPIResult(result))
	}),
}

func init() {
	apiCallCmd.Flags().StringToString("param", nil, "method parameter key=value (repeatable)")
	apiCallCmd.Flags().Bool("raw", false, "output raw Flickr JSON inside data.raw")
	apiCallCmd.Flags().String("auth", "optional", "auth requirement: optional|required|none")

	apiCmd.AddCommand(apiCallCmd)
	apiCmd.AddCommand(apiMethodsCmd)
	apiCmd.AddCommand(apiMethodInfoCmd)
}
