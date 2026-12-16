package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/plenarai/cli/internal/auth"
	"github.com/plenarai/cli/internal/opaque"
	"github.com/plenarai/cli/internal/opaquechat"
)

const providerHelp = `How to get a node ID:
  - From the catalog: run 'plenarai providers'. The first column is the node ID.
  - From the operator: their node prints its ID when it starts.
Save it once with 'plenarai use NODE_ID'; ask and chat will then use it.`

const fingerprintHelp = `The fingerprint identifies the node's encryption keys. It is added for you the first time,
and you are warned if it ever changes. To be sure nobody is impersonating the node, compare
it with the one the operator sees when their node starts, or pass it with --fingerprint.`

func init() {
	var fingerprint string
	var clearSaved bool
	use := &cobra.Command{
		Use:   "use [NODE_ID]",
		Short: "Save the provider that ask and chat use by default, or show it",
		Long:  "Save the provider that ask and chat use by default. Without arguments, show it.\n\n" + providerHelp + "\n\n" + fingerprintHelp,
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			auth.LoadConfig()
			fingerprint = strings.ToLower(strings.TrimSpace(fingerprint))
			if clearSaved {
				if len(args) > 0 || fingerprint != "" {
					return fmt.Errorf("--clear cannot be combined with a node ID or fingerprint")
				}
				if err := saveProvider("", ""); err != nil {
					return err
				}
				fmt.Println("Default provider removed.")
				return nil
			}
			savedID, savedPin := savedProvider()
			if len(args) == 0 && fingerprint == "" {
				if savedID == "" {
					fmt.Println("No default provider saved.\n\n" + providerHelp)
					return nil
				}
				fmt.Printf("Node ID:     %s\n", savedID)
				if savedPin == "" {
					savedPin = "(added automatically when you start a chat)"
				}
				fmt.Printf("Fingerprint: %s\n", savedPin)
				return nil
			}
			id := savedID
			if len(args) == 1 {
				id = strings.ToLower(strings.TrimSpace(args[0]))
			}
			if !opaque.ValidID(id) {
				return fmt.Errorf("a valid node ID is required, for example 5a3fe87f-1b2f-4bef-abd8-942402dfc331\n\n%s", providerHelp)
			}
			if fingerprint == "" && id == savedID {
				fingerprint = savedPin
			}
			automatic := fingerprint == ""
			if automatic {
				// Not fatal: chat looks it up again when it starts.
				fingerprint, _ = opaquechat.LookupFingerprint(id)
			} else {
				if _, err := opaquechat.GetProvider(id, fingerprint); err != nil {
					return fmt.Errorf("provider not saved: %w", err)
				}
			}
			if err := saveProvider(id, fingerprint); err != nil {
				return err
			}
			fmt.Printf("Default provider saved: %s\n", id)
			fmt.Println("Ask it a question:    plenarai ask \"your question\"")
			fmt.Println("Start encrypted chat: plenarai chat")
			if fingerprint != "" {
				fmt.Printf("Fingerprint: %s\n", fingerprint)
				if automatic {
					fmt.Println("Added automatically. You can compare it with the one the operator sees when their node starts.")
				}
			}
			return nil
		},
	}
	use.Flags().StringVar(&fingerprint, "fingerprint", "", "check the node against this fingerprint from its operator (default: added automatically)")
	use.Flags().BoolVar(&clearSaved, "clear", false, "remove the saved provider")
	rootCmd.AddCommand(use)
}

func savedProvider() (id, fingerprint string) {
	return viper.GetString("provider.node_id"), viper.GetString("provider.fingerprint")
}

func saveProvider(id, fingerprint string) error {
	viper.Set("provider.node_id", id)
	viper.Set("provider.fingerprint", fingerprint)
	return auth.SaveConfig()
}

// withSavedProvider fills in what the user left out. A saved fingerprint only
// ever applies to the node it was saved with.
func withSavedProvider(id, fingerprint string) (string, string) {
	savedID, savedPin := savedProvider()
	if id == "" {
		id = savedID
	}
	if fingerprint == "" && id == savedID {
		fingerprint = savedPin
	}
	return id, fingerprint
}

// resolveFingerprint looks up a missing fingerprint and saves it for the default
// provider, so the next chat notices if the node's keys change.
func resolveFingerprint(id, fingerprint string) (string, error) {
	if fingerprint != "" {
		return fingerprint, nil
	}
	fingerprint, err := opaquechat.LookupFingerprint(id)
	if err != nil {
		return "", fmt.Errorf("could not get the fingerprint of node %s, which chat needs to encrypt your messages. Check that the node is online with 'plenarai providers' and try again: %w", id, err)
	}
	fmt.Printf("Fingerprint added automatically: %s\n", fingerprint)
	if savedID, _ := savedProvider(); savedID == id {
		if err := saveProvider(id, fingerprint); err != nil {
			return "", err
		}
	}
	return fingerprint, nil
}

func errChooseProvider() error {
	return errors.New("choose a provider first.\n\n" + providerHelp)
}
