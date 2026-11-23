// Package newapi is the signed-in New API site: the gate that keeps the
// window shut until the user signs in to one, the Overview of its account,
// and Token management, its API tokens, each of which can be made a
// provider (a channel) of its own. Off, the pages leave the window; the
// providers made of tokens stay and keep working.
package newapi

import (
	"github.com/yetone/magpie/internal/newapi"
	"github.com/yetone/magpie/internal/pluginrt"
)

func init() {
	pluginrt.Register(pluginrt.Manifest{
		ID: "newapi", API: "^1", Requires: []string{"window", "providers"}, Essential: true,
		Name: "Sites", Sub: "Sign in to your New API sites: the balance and usage, the API tokens, and a token added as a provider",
		One: "Signed in to a site", Many: "Signed in to {n} sites",
		// on while a site is signed in to: off, its sign-in would be kept
		// with nowhere to see or end it
		InUse: func() (int, error) {
			sites, _, err := newapi.List()
			if err != nil {
				return 0, err
			}
			n := 0
			for _, s := range sites {
				if s.SignedIn() {
					n++
				}
			}
			return n, nil
		},
		Parts:  []pluginrt.Part{{Slot: "nav.page", Key: "site"}, {Slot: "nav.page", Key: "tokens"}},
		Client: []string{"i18n.js", "newapi.css", "client.js", "page.js"},
	})
}
