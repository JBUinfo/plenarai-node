package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/plenarai/cli/internal/auth"
	"github.com/plenarai/cli/internal/opaque"
	"github.com/plenarai/cli/internal/opaquechat"
	"github.com/plenarai/cli/internal/tui"
)

// runMenu shows the menu again after each chat, until the user quits.
func runMenu(cmd *cobra.Command) error {
	notice := ""
	for {
		auth.LoadConfig()
		providerID, _ := savedProvider()
		action, err := tui.Run(tui.Options{ProviderID: providerID, SaveProvider: useProvider, Notice: notice})
		if err != nil || !action.Chat {
			return err
		}
		// Flags belong to the chat command; every menu chat starts clean.
		chatConversationID, chatNodeID, chatFingerprint = action.ConversationID, "", ""
		chatMode, chatPrivacy, chatCost = "directed", opaque.PrivacyMode, 1
		notice = ""
		if err := runChat(cmd, nil); err != nil {
			notice = fmt.Sprintf("The chat ended: %v", err)
		}
	}
}

// useProvider saves the default provider. Choosing the same node again keeps
// its fingerprint, so a change of keys is still noticed.
func useProvider(id string) error {
	_, fingerprint := withSavedProvider(id, "")
	if fingerprint == "" {
		var err error
		if fingerprint, err = opaquechat.LookupFingerprint(id); err != nil {
			return fmt.Errorf("the provider could not be saved: %w", err)
		}
	}
	return saveProvider(id, fingerprint)
}
